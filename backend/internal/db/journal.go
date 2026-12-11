package db

import (
	"context"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

type JournalStudent struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	Program       string `json:"program"`
	WeeklyPlan    string `json:"weekly_plan"`
	WeeklyMinutes *int   `json:"weekly_minutes"`
	RateKopecks   *int64 `json:"rate_kopecks"`
	Revision      int64  `json:"revision"`
	HasCover      bool   `json:"has_cover"`
}

type JournalProfileInput struct {
	WeeklyPlan       string `json:"weekly_plan"`
	WeeklyMinutes    *int   `json:"weekly_minutes"`
	RateKopecks      *int64 `json:"rate_kopecks"`
	ExpectedRevision int64  `json:"expected_revision"`
}

type JournalLessonInput struct {
	Status           string `json:"status"`
	Payment          string `json:"payment"`
	HomeworkID       *int64 `json:"homework_id"`
	ExpectedRevision int64  `json:"expected_revision"`
}

type JournalLessonRevision struct {
	ID       int64 `json:"id"`
	Revision int64 `json:"revision"`
}

type JournalLessonPatch struct {
	Status  string                  `json:"status"`
	Payment string                  `json:"payment"`
	Lessons []JournalLessonRevision `json:"lessons"`
}

type JournalMaterial struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Shared bool   `json:"shared"`
}

type JournalLesson struct {
	ID             int64             `json:"id"`
	Title          string            `json:"title"`
	StartAt        time.Time         `json:"start_at"`
	EndAt          time.Time         `json:"end_at"`
	Individual     bool              `json:"individual"`
	TeacherName    string            `json:"teacher_name"`
	Status         string            `json:"status"`
	Payment        string            `json:"payment,omitempty"`
	Revision       int64             `json:"revision"`
	HomeworkID     *int64            `json:"homework_id"`
	HomeworkTitle  string            `json:"homework_title"`
	HomeworkStatus string            `json:"homework_status"`
	Materials      []JournalMaterial `json:"materials"`
}

type JournalHomeworkOption struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
}

type JournalView struct {
	Student         *JournalStudent          `json:"student,omitempty"`
	Lessons         []JournalLesson          `json:"lessons"`
	HomeworkOptions *[]JournalHomeworkOption `json:"homework_options,omitempty"`
	NextCursor      *int64                   `json:"next_cursor,omitempty"`
}

const journalStudentsSQL = `SELECT s.id,s.name,ts.program,COALESCE(p.weekly_plan,''),
 COALESCE(p.weekly_minutes,c.weekly_minutes),COALESCE(p.rate_kopecks,c.rate_minor),COALESCE(p.revision,0),
 EXISTS(SELECT 1 FROM journal_covers jc WHERE jc.teacher_id=ts.teacher_id AND jc.student_id=s.id)
 FROM teacher_students ts JOIN users s ON s.id=ts.student_id AND s.status='active' AND s.role='student'
 LEFT JOIN journal_student_profiles p ON p.teacher_id=ts.teacher_id AND p.student_id=s.id
 LEFT JOIN crm_students c ON c.teacher_id=ts.teacher_id AND c.platform_student_id=s.id
 WHERE ts.teacher_id=$1 AND ts.status='active'`

func (db *DB) ListJournalStudents(ctx context.Context, teacher int64) ([]JournalStudent, error) {
	var result []JournalStudent
	err := db.learningTx(ctx, teacher, "teacher", func(tx pgx.Tx) error {
		var err error
		result, err = journalRows[JournalStudent](ctx, tx, journalStudentsSQL+` ORDER BY s.name,s.id`, teacher)
		return err
	})
	return result, err
}

func journalRows[T any](ctx context.Context, tx pgx.Tx, query string, args ...any) ([]T, error) {
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[T])
}

func (db *DB) UpdateJournalProfile(ctx context.Context, teacher, student int64, input JournalProfileInput) error {
	plan := strings.TrimSpace(input.WeeklyPlan)
	if !utf8.ValidString(plan) || strings.ContainsRune(plan, 0) || utf8.RuneCountInString(plan) > 2000 || input.ExpectedRevision < 0 ||
		(input.WeeklyMinutes != nil && (*input.WeeklyMinutes < 0 || *input.WeeklyMinutes > 10080)) ||
		(input.RateKopecks != nil && (*input.RateKopecks < 0 || *input.RateKopecks > 10000000000)) {
		return ErrValidation
	}
	return db.learningTx(ctx, teacher, "teacher", func(tx pgx.Tx) error {
		var id int64
		if err := tx.QueryRow(ctx, `SELECT s.id FROM teacher_students ts JOIN users s ON s.id=ts.student_id
 WHERE ts.teacher_id=$1 AND ts.student_id=$2 AND ts.status='active' AND s.status='active' AND s.role='student' FOR UPDATE OF ts`, teacher, student).Scan(&id); err != nil {
			return err
		}
		if input.ExpectedRevision == 0 {
			result, err := tx.Exec(ctx, `INSERT INTO journal_student_profiles(teacher_id,student_id,weekly_plan,rate_kopecks,weekly_minutes)
 VALUES($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING`, teacher, student, plan, input.RateKopecks, input.WeeklyMinutes)
			if err == nil && result.RowsAffected() == 0 {
				return ErrRevisionConflict
			}
			return err
		}
		result, err := tx.Exec(ctx, `UPDATE journal_student_profiles SET weekly_plan=$3,rate_kopecks=$4,weekly_minutes=$6,revision=revision+1
 WHERE teacher_id=$1 AND student_id=$2 AND revision=$5`, teacher, student, plan, input.RateKopecks, input.ExpectedRevision, input.WeeklyMinutes)
		if err == nil && result.RowsAffected() == 0 {
			return ErrRevisionConflict
		}
		return err
	})
}

const journalLessonScope = ` FROM lesson_participants lp
 JOIN lessons l ON l.id=lp.lesson_id
 JOIN users t ON t.id=l.teacher_id AND t.status='active' AND t.role='teacher'
 JOIN users s ON s.id=lp.student_id AND s.status='active' AND s.role='student'
 JOIN teacher_students ts ON ts.teacher_id=t.id AND ts.student_id=s.id AND ts.status='active'`

func journalLockLesson(ctx context.Context, tx pgx.Tx, teacher, student, lesson int64) error {
	var id int64
	return tx.QueryRow(ctx, `SELECT l.id`+journalLessonScope+` WHERE l.teacher_id=$1 AND s.id=$2 AND l.id=$3 FOR UPDATE OF l FOR SHARE OF ts,lp`, teacher, student, lesson).Scan(&id)
}

const journalLessonProjection = `SELECT l.id,l.title,l.start_at,l.end_at,l.student_id IS NOT NULL,t.name,
 COALESCE(NULLIF(e.status,'planned'),CASE WHEN l.started_at IS NOT NULL AND l.end_at<=now() THEN 'completed'
                       WHEN l.started_at IS NOT NULL THEN 'in_progress' ELSE 'planned' END),
 CASE WHEN $3='teacher' THEN COALESCE(e.payment,'unmarked') ELSE '' END,
 COALESCE(e.revision,0), a.id,COALESCE(w.title,''),
 CASE WHEN a.id IS NULL THEN 'unassigned'
      WHEN last.is_late AND last.status IN ('submitted','reviewed') THEN 'late'
      WHEN last.had_deadline AND last.status IN ('submitted','reviewed') THEN 'on_time'
      WHEN last.status='reviewed' THEN 'reviewed'
      WHEN last.status='submitted' THEN 'submitted'
      WHEN a.status<>'active' THEN 'closed'
      WHEN a.due_at<=now() THEN 'overdue'
      WHEN last.status='draft' THEN 'in_progress' ELSE 'not_started' END,
 COALESCE((SELECT jsonb_agg(jsonb_build_object('id',m.id,'name',m.name,'shared',m.shared) ORDER BY m.id)
 FROM journal_materials m WHERE m.lesson_id=l.id AND m.student_id=s.id AND ($3='teacher' OR m.shared)),'[]'::jsonb)`

func (db *DB) GetJournal(ctx context.Context, actor, student int64, role string, cursor int64, materialsOnly bool) (JournalView, error) {
	var result JournalView
	if role != "teacher" && (role != "student" || actor != student) {
		return result, ErrNotFound
	}
	err := db.learningTx(ctx, actor, role, func(tx pgx.Tx) error {
		if role == "teacher" {
			profiles, err := journalRows[JournalStudent](ctx, tx, journalStudentsSQL+` AND s.id=$2`, actor, student)
			if err != nil {
				return err
			}
			if len(profiles) == 0 {
				return ErrNotFound
			}
			result.Student = &profiles[0]
			options, err := journalRows[JournalHomeworkOption](ctx, tx, `SELECT a.id,w.title FROM assignments a JOIN worksheets w ON w.id=a.worksheet_id
 WHERE a.assigned_by=$1 AND a.student_id=$2 AND a.lesson_id IS NULL ORDER BY a.id DESC`, actor, student)
			if err != nil {
				return err
			}
			result.HomeworkOptions = &options
		}
		const pageSize = 50
		lessons, err := journalRows[JournalLesson](ctx, tx, journalLessonProjection+journalLessonScope+`
 LEFT JOIN journal_lesson_entries e ON e.lesson_id=l.id AND e.student_id=s.id
 LEFT JOIN assignments a ON a.id=e.homework_id AND a.assigned_by=t.id AND a.student_id=s.id AND a.lesson_id IS NULL
 LEFT JOIN worksheets w ON w.id=a.worksheet_id
 LEFT JOIN LATERAL (SELECT status,is_late,had_deadline FROM attempts WHERE assignment_id=a.id ORDER BY attempt_no DESC LIMIT 1) last ON true
 WHERE s.id=$2 AND ($3='student' OR t.id=$1)
 AND (NOT $6::boolean OR EXISTS (SELECT 1 FROM journal_materials m
     WHERE m.lesson_id=l.id AND m.student_id=s.id AND ($3='teacher' OR m.shared)))
 AND ($4::bigint=0 OR (l.start_at,l.id) < (SELECT l.start_at,l.id`+journalLessonScope+`
 WHERE l.id=$4 AND s.id=$2 AND ($3='student' OR t.id=$1)))
 ORDER BY l.start_at DESC,l.id DESC LIMIT $5`, actor, student, role, cursor, pageSize+1, materialsOnly)
		if err != nil {
			return err
		}
		if len(lessons) > pageSize {
			id := lessons[pageSize-1].ID
			result.NextCursor = &id
			lessons = lessons[:pageSize]
		}
		result.Lessons = lessons
		return nil
	})
	return result, err
}

func (db *DB) UpdateJournalLesson(ctx context.Context, teacher, student, lesson int64, input JournalLessonInput) error {
	if !validJournalStatus(input.Status) || !validJournalPayment(input.Payment) ||
		input.ExpectedRevision < 0 || (input.HomeworkID != nil && *input.HomeworkID <= 0) {
		return ErrValidation
	}
	return db.learningTx(ctx, teacher, "teacher", func(tx pgx.Tx) error {
		if err := journalLockLesson(ctx, tx, teacher, student, lesson); err != nil {
			return err
		}
		if input.HomeworkID != nil {
			var id int64
			if err := tx.QueryRow(ctx, `SELECT id FROM assignments WHERE id=$1 AND assigned_by=$2 AND student_id=$3 AND lesson_id IS NULL FOR SHARE`, *input.HomeworkID, teacher, student).Scan(&id); err != nil {
				return err
			}
		}
		if err := ensureJournalEntry(ctx, tx, lesson, student); err != nil {
			return err
		}
		result, err := tx.Exec(ctx, `UPDATE journal_lesson_entries SET status=$3,payment=$4,homework_id=$5,revision=revision+1
 WHERE lesson_id=$1 AND student_id=$2 AND revision=$6`, lesson, student, input.Status, input.Payment, input.HomeworkID, input.ExpectedRevision)
		if err == nil && result.RowsAffected() == 0 {
			return ErrRevisionConflict
		}
		return err
	})
}

func validJournalStatus(status string) bool {
	return slices.Contains([]string{"planned", "trial", "completed", "cancelled", "rescheduled", "no_show"}, status)
}

func validJournalPayment(payment string) bool {
	return slices.Contains([]string{"unmarked", "paid", "partial", "unpaid"}, payment)
}

func (db *DB) PatchJournalLessons(ctx context.Context, teacher, student int64, patch JournalLessonPatch) error {
	if len(patch.Lessons) == 0 || len(patch.Lessons) > 50 ||
		(patch.Status == "") == (patch.Payment == "") ||
		(patch.Status != "" && !validJournalStatus(patch.Status)) ||
		(patch.Payment != "" && !validJournalPayment(patch.Payment)) {
		return ErrValidation
	}
	// Acquire shared lesson locks in a consistent order for concurrent edits.
	slices.SortFunc(patch.Lessons, func(a, b JournalLessonRevision) int {
		if a.ID < b.ID {
			return -1
		}
		if a.ID > b.ID {
			return 1
		}
		return 0
	})
	for index, lesson := range patch.Lessons {
		if lesson.ID <= 0 || lesson.Revision < 0 || (index > 0 && patch.Lessons[index-1].ID == lesson.ID) {
			return ErrValidation
		}
	}
	return db.learningTx(ctx, teacher, "teacher", func(tx pgx.Tx) error {
		for _, lesson := range patch.Lessons {
			if err := journalLockLesson(ctx, tx, teacher, student, lesson.ID); err != nil {
				return err
			}
			if err := ensureJournalEntry(ctx, tx, lesson.ID, student); err != nil {
				return err
			}
			result, err := tx.Exec(ctx, `UPDATE journal_lesson_entries
 SET status=COALESCE(NULLIF($3,''),status),payment=COALESCE(NULLIF($4,''),payment),revision=revision+1
 WHERE lesson_id=$1 AND student_id=$2 AND revision=$5`, lesson.ID, student, patch.Status, patch.Payment, lesson.Revision)
			if err != nil {
				return err
			}
			if result.RowsAffected() == 0 {
				return ErrRevisionConflict
			}
		}
		return nil
	})
}

func ensureJournalEntry(ctx context.Context, tx pgx.Tx, lesson, student int64) error {
	_, err := tx.Exec(ctx, `INSERT INTO journal_lesson_entries(lesson_id,student_id) VALUES($1,$2) ON CONFLICT DO NOTHING`, lesson, student)
	return err
}
