package db

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const assignmentColumns = "id,worksheet_id,student_id,assigned_by,group_id,distribution_id::text,due_at,status,assigned_at,max_attempts,feedback_mode"
const attemptColumns = "id,assignment_id,worksheet_id,attempt_no,status,started_at,submitted_at,result_published_at,is_late,result_published_by"

func activeLearningUser(ctx context.Context, tx pgx.Tx, id int64, role string) error {
	var actual string
	err := tx.QueryRow(ctx, "SELECT role FROM users WHERE id=$1 AND status='active' AND role IN ('teacher','student') FOR SHARE", id).Scan(&actual)
	if err != nil {
		return worksheetError(err)
	}
	if role != "" && actual != role {
		return ErrNotFound
	}
	return nil
}

func (db *DB) learningTx(ctx context.Context, actor int64, role string, action func(pgx.Tx) error) error {
	if actor <= 0 {
		return ErrValidation
	}
	tx, err := db.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = activeLearningUser(ctx, tx, actor, role); err != nil {
		return err
	}
	if err = action(tx); err != nil {
		return worksheetError(err)
	}
	return worksheetError(tx.Commit(ctx))
}

func scanAssignment(row pgx.Row, includeTitle bool, catalog ...bool) (*Assignment, error) {
	a := new(Assignment)
	fields := []any{&a.ID, &a.WorksheetID, &a.StudentID, &a.AssignedBy, &a.GroupID, &a.DistributionID, &a.DueAt, &a.Status, &a.AssignedAt, &a.MaxAttempts, &a.FeedbackMode}
	if includeTitle {
		fields = append(fields, &a.WorksheetTitle)
	}
	if len(catalog) != 0 && catalog[0] {
		fields = append(fields, &a.Subject, &a.AttemptID, &a.AttemptStatus, &a.Progress)
	}
	err := row.Scan(fields...)
	if err != nil {
		return nil, worksheetError(err)
	}
	return a, nil
}

// assignmentForActor must be called after verifying the actor in the same transaction.
func assignmentForActor(ctx context.Context, tx pgx.Tx, actor, id int64) (*Assignment, error) {
	a, err := scanAssignment(tx.QueryRow(ctx, "SELECT "+assignmentColumns+` FROM assignments a
 WHERE a.id=$1 AND (a.student_id=$2 OR a.assigned_by=$2)
 AND (a.lesson_id IS NULL OR EXISTS(SELECT 1 FROM lessons l JOIN lesson_participants lp ON lp.lesson_id=l.id
 JOIN users learner ON learner.id=lp.student_id AND learner.status='active' AND learner.role='student'
 JOIN users teacher ON teacher.id=l.teacher_id AND teacher.status='active' AND teacher.role='teacher'
 WHERE l.id=a.lesson_id AND l.teacher_id=a.assigned_by AND l.started_at IS NOT NULL AND lp.student_id=a.student_id))
 AND ((a.student_id=$2 AND a.lesson_id IS NULL) OR EXISTS(
 SELECT 1 FROM teacher_students ts WHERE ts.teacher_id=a.assigned_by AND ts.student_id=a.student_id AND ts.status='active'))
 FOR UPDATE`, id, actor), false)
	if err != nil {
		return nil, err
	}
	var inLesson bool
	if err := tx.QueryRow(ctx, "SELECT lesson_id IS NOT NULL FROM assignments WHERE id=$1", id).Scan(&inLesson); err != nil {
		return nil, worksheetError(err)
	}
	if a.AssignedBy == actor || inLesson {
		var linked int
		if err := tx.QueryRow(ctx, "SELECT 1 FROM teacher_students WHERE teacher_id=$1 AND student_id=$2 AND status='active' FOR SHARE", a.AssignedBy, a.StudentID).Scan(&linked); err != nil {
			return nil, worksheetError(err)
		}
	}
	return a, nil
}

func runnableAssignment(ctx context.Context, tx pgx.Tx, a *Assignment) error {
	var allowed bool
	err := tx.QueryRow(ctx, `SELECT a.status='active'
 AND EXISTS(SELECT 1 FROM teacher_students ts JOIN users t ON t.id=ts.teacher_id
 WHERE ts.teacher_id=a.assigned_by AND ts.student_id=a.student_id AND ts.status='active'
 AND t.status='active' AND t.role='teacher') FROM assignments a WHERE a.id=$1`, a.ID).Scan(&allowed)
	if err != nil {
		return err
	}
	if !allowed {
		return ErrWorkClosed
	}
	var linked int
	if err := tx.QueryRow(ctx, "SELECT 1 FROM teacher_students ts JOIN users t ON t.id=ts.teacher_id WHERE ts.teacher_id=$1 AND ts.student_id=$2 AND ts.status='active' AND t.role='teacher' AND t.status='active' FOR SHARE OF ts,t", a.AssignedBy, a.StudentID).Scan(&linked); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrWorkClosed
		}
		return err
	}
	return nil
}

func sameDue(a, b *time.Time) bool {
	return a == nil && b == nil || a != nil && b != nil && a.Equal(*b)
}
func sameGroup(a, b *int64) bool { return a == nil && b == nil || a != nil && b != nil && *a == *b }

// AssignWorksheet uses a caller-supplied UUID as the stable key for one distribution.
func (db *DB) AssignWorksheet(ctx context.Context, teacher, worksheet, student int64, distribution string, due *time.Time, feedback ...string) (*Assignment, error) {
	if student <= 0 {
		return nil, ErrValidation
	}
	result, err := db.distributeWorksheet(ctx, teacher, worksheet, &student, nil, distribution, due, feedback)
	if err != nil {
		return nil, err
	}
	return result[0], nil
}

// AssignWorksheetToGroup snapshots eligible members; retries with the same UUID reuse that snapshot.
func (db *DB) AssignWorksheetToGroup(ctx context.Context, teacher, worksheet, group int64, distribution string, due *time.Time, feedback ...string) ([]*Assignment, error) {
	if group <= 0 {
		return nil, ErrValidation
	}
	return db.distributeWorksheet(ctx, teacher, worksheet, nil, &group, distribution, due, feedback)
}

func (db *DB) distributeWorksheet(ctx context.Context, teacher, worksheet int64, student, group *int64, distribution string, due *time.Time, feedback []string) ([]*Assignment, error) {
	mode := FeedbackTeacherReview
	if len(feedback) > 1 {
		return nil, ErrValidation
	}
	if len(feedback) == 1 && feedback[0] != "" {
		mode = feedback[0]
	}
	if mode != FeedbackTeacherReview && mode != FeedbackImmediate {
		return nil, fmt.Errorf("%w: invalid feedback mode", ErrValidation)
	}
	var uuid pgtype.UUID
	distribution = strings.ToLower(strings.TrimSpace(distribution))
	if err := uuid.Scan(distribution); err != nil || !uuid.Valid {
		return nil, ErrValidation
	}
	if due != nil {
		d := due.UTC().Truncate(time.Microsecond)
		due = &d
	}
	result := make([]*Assignment, 0)
	err := db.mutateWorksheet(ctx, teacher, worksheet, false, func(tx pgx.Tx, w *Worksheet) error {
		// Serialize retries even if the same UUID is mistakenly used with another worksheet.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", distribution); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, "SELECT "+assignmentColumns+" FROM assignments WHERE distribution_id=$1 ORDER BY id", distribution)
		if err != nil {
			return err
		}
		for rows.Next() {
			a, err := scanAssignment(rows, false)
			if err != nil {
				rows.Close()
				return err
			}
			result = append(result, a)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		if len(result) > 0 {
			for _, a := range result {
				if a.AssignedBy != teacher || a.WorksheetID != worksheet || a.FeedbackMode != mode || !sameGroup(a.GroupID, group) || !sameDue(a.DueAt, due) || student != nil && (len(result) != 1 || a.StudentID != *student) {
					return ErrConflict
				}
			}
			return nil
		}
		if w.Status != "published" {
			return ErrWorksheetLocked
		}
		var lessonOnly bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM assignments WHERE worksheet_id=$1 AND lesson_task_id IS NOT NULL)", worksheet).Scan(&lessonOnly); err != nil {
			return err
		}
		if lessonOnly {
			return ErrWorksheetLocked
		}
		students := []int64{}
		if group != nil {
			var g int64
			if err := tx.QueryRow(ctx, "SELECT id FROM groups WHERE id=$1 AND teacher_id=$2 AND status='active' FOR SHARE", *group, teacher).Scan(&g); err != nil {
				return worksheetError(err)
			}
			rows, err := tx.Query(ctx, `SELECT s.id FROM group_members gm JOIN users s ON s.id=gm.student_id
    JOIN teacher_students ts ON ts.teacher_id=$2 AND ts.student_id=s.id AND ts.status='active'
    WHERE gm.group_id=$1 AND s.role='student' AND s.status='active' ORDER BY s.id FOR SHARE OF s,ts,gm`, *group, teacher)
			if err != nil {
				return err
			}
			for rows.Next() {
				var id int64
				if err := rows.Scan(&id); err != nil {
					rows.Close()
					return err
				}
				students = append(students, id)
			}
			err = rows.Err()
			rows.Close()
			if err != nil {
				return err
			}
			if len(students) == 0 {
				return fmt.Errorf("%w: no eligible group members", ErrValidation)
			}
		} else {
			var id int64
			err := tx.QueryRow(ctx, `SELECT s.id FROM users s JOIN teacher_students ts ON ts.student_id=s.id
    WHERE s.id=$1 AND s.role='student' AND s.status='active' AND ts.teacher_id=$2 AND ts.status='active' FOR SHARE OF s,ts`, *student, teacher).Scan(&id)
			if err != nil {
				return worksheetError(err)
			}
			students = append(students, id)
		}
		for _, id := range students {
			a, err := scanAssignment(tx.QueryRow(ctx, "INSERT INTO assignments(worksheet_id,student_id,assigned_by,group_id,distribution_id,due_at,max_attempts,feedback_mode) VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING "+assignmentColumns, worksheet, id, teacher, group, distribution, due, w.MaxAttempts, mode), false)
			if err != nil {
				return err
			}
			result = append(result, a)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (db *DB) GetAssignment(ctx context.Context, actor, id int64) (*Assignment, error) {
	var result *Assignment
	err := db.learningTx(ctx, actor, "", func(tx pgx.Tx) error {
		var err error
		result, err = assignmentForActor(ctx, tx, actor, id)
		if err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT a.lesson_id,w.title, w.subject, u.name, latest.id, latest.status,
   CASE WHEN latest.id IS NOT NULL THEN jsonb_build_object('saved', progress.saved, 'total', progress.total) END,
   ($3=a.assigned_by AND u.status='active' AND u.telegram_id IS NOT NULL AND u.telegram_reminders
    AND a.status='active' AND (a.due_at IS NULL OR a.due_at>=now())
    AND coalesce(latest.status,'draft')='draft')
   FROM assignments a JOIN worksheets w ON w.id=a.worksheet_id JOIN users u ON u.id=a.student_id
   LEFT JOIN LATERAL (SELECT id,status FROM attempts WHERE assignment_id=a.id ORDER BY attempt_no DESC LIMIT 1) latest ON true
   LEFT JOIN LATERAL (SELECT count(*) AS total,
    count(*) FILTER (WHERE coalesce(answer_text,'')<>'' OR (answer_data IS NOT NULL AND answer_data<>'null'::jsonb)) AS saved
    FROM attempt_answers WHERE attempt_id=latest.id) progress ON latest.id IS NOT NULL
   WHERE a.id=$1 AND a.student_id=$2`, result.ID, result.StudentID, actor).
			Scan(&result.LessonID, &result.WorksheetTitle, &result.Subject, &result.StudentName, &result.AttemptID, &result.AttemptStatus, &result.Progress, &result.CanRemind)
	})
	return result, err
}

func (db *DB) ListStudentAssignments(ctx context.Context, student, before int64, limit int) ([]*Assignment, error) {
	return db.ListStudentAssignmentsByTab(ctx, student, before, limit, "")
}
func (db *DB) ListStudentAssignmentsByTab(ctx context.Context, student, before int64, limit int, tab string, sorts ...string) ([]*Assignment, error) {
	return db.listAssignments(ctx, student, "student", before, limit, tab, sorts...)
}
func (db *DB) ListTeacherAssignments(ctx context.Context, teacher, before int64, limit int) ([]*Assignment, error) {
	return db.listAssignments(ctx, teacher, "teacher", before, limit, "")
}
func validDeadlineSort(s string) bool { return s == "" || s == "deadline" || s == "deadline_desc" }
func (db *DB) listAssignments(ctx context.Context, actor int64, role string, before int64, limit int, tab string, sorts ...string) ([]*Assignment, error) {
	sort := ""
	if len(sorts) > 0 {
		sort = sorts[0]
	}
	if !validDeadlineSort(sort) {
		return nil, ErrValidation
	}
	if before < 0 {
		return nil, ErrValidation
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	switch tab {
	case "", "active", "pending", "completed":
	default:
		return nil, ErrValidation
	}
	result := make([]*Assignment, 0)
	err := db.learningTx(ctx, actor, role, func(tx pgx.Tx) error {
		filter := "student_id=$1"
		if role == "teacher" {
			filter = "assigned_by=$1 AND EXISTS(SELECT 1 FROM teacher_students ts WHERE ts.teacher_id=$1 AND ts.student_id=assignments.student_id AND ts.status='active')"
		}
		rows, err := tx.Query(ctx, `WITH visible AS (
			SELECT `+assignmentColumns+`, latest.latest_id, latest.latest_status
			FROM assignments
			LEFT JOIN LATERAL (
				SELECT id AS latest_id, status AS latest_status
				FROM attempts WHERE assignment_id=assignments.id ORDER BY attempt_no DESC LIMIT 1
			) latest ON true
			WHERE lesson_id IS NULL AND `+filter+`
			AND CASE $4::text
				WHEN 'active' THEN status='active'
					AND coalesce(latest.latest_status,'draft')='draft'
				WHEN 'pending' THEN latest.latest_status='submitted'
				WHEN 'completed' THEN latest.latest_status='reviewed' OR (coalesce(latest.latest_status,'draft')='draft'
					AND status<>'active')
				ELSE true END
			), ranked AS (
                SELECT visible.*,row_number() OVER (ORDER BY CASE WHEN $5::text='deadline' THEN due_at END ASC NULLS LAST, CASE WHEN $5='deadline_desc' THEN due_at END DESC NULLS LAST,id DESC) AS position FROM visible
            ), listed AS (
                SELECT * FROM ranked WHERE $2::bigint=0 OR ($5='' AND id<$2) OR ($5<>'' AND position>(SELECT position FROM ranked WHERE id=$2)) ORDER BY position LIMIT $3
        )
		SELECT listed.id, listed.worksheet_id, listed.student_id, listed.assigned_by,
			listed.group_id, listed.distribution_id, listed.due_at, listed.status,
			listed.assigned_at, listed.max_attempts, listed.feedback_mode,
			w.title, w.subject, listed.latest_id, listed.latest_status,
			CASE WHEN listed.latest_id IS NOT NULL THEN jsonb_build_object('saved', progress.saved, 'total', progress.total) END
		FROM listed JOIN worksheets w ON w.id=listed.worksheet_id
		LEFT JOIN LATERAL (
			SELECT count(*) AS total,
				count(*) FILTER (WHERE coalesce(answer_text, '')<>'' OR (answer_data IS NOT NULL AND answer_data<>'null'::jsonb)) AS saved
			FROM attempt_answers WHERE attempt_id=listed.latest_id
		) progress ON listed.latest_id IS NOT NULL
		ORDER BY listed.position`, actor, before, limit, tab, sort)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			a, err := scanAssignment(rows, true, true)
			if err != nil {
				return err
			}
			result = append(result, a)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (db *DB) SetAssignmentStatus(ctx context.Context, teacher, id int64, status string) error {
	if status != "active" && status != "closed" && status != "cancelled" {
		return ErrValidation
	}
	return db.learningTx(ctx, teacher, "teacher", func(tx pgx.Tx) error {
		a, err := assignmentForActor(ctx, tx, teacher, id)
		if err != nil {
			return err
		}
		if a.AssignedBy != teacher {
			return ErrNotFound
		}
		_, err = tx.Exec(ctx, "UPDATE assignments SET status=$2 WHERE id=$1", id, status)
		return err
	})
}

func (db *DB) CloseAssignment(ctx context.Context, teacher, id int64) error {
	return db.SetAssignmentStatus(ctx, teacher, id, "closed")
}

func (db *DB) UpdateAssignmentDeadline(ctx context.Context, teacher, id int64, due *time.Time) error {
	return db.learningTx(ctx, teacher, "teacher", func(tx pgx.Tx) error {
		a, err := assignmentForActor(ctx, tx, teacher, id)
		if err != nil {
			return err
		}
		if a.AssignedBy != teacher {
			return ErrNotFound
		}
		_, err = tx.Exec(ctx, "UPDATE assignments SET due_at=$2 WHERE id=$1", id, due)
		return err
	})
}

// scanAttempt deliberately contains no answers or grading internals.
func scanAttempt(row pgx.Row) (*Attempt, error) {
	a := new(Attempt)
	err := row.Scan(&a.ID, &a.AssignmentID, &a.WorksheetID, &a.AttemptNo, &a.Status, &a.StartedAt, &a.SubmittedAt, &a.ResultPublishedAt, &a.IsLate, &a.ResultPublishedBy)
	if err != nil {
		return nil, worksheetError(err)
	}
	return a, nil
}

func attemptForActor(ctx context.Context, tx pgx.Tx, actor, id int64) (*Attempt, *Assignment, error) {
	var assignmentID int64
	if err := tx.QueryRow(ctx, "SELECT assignment_id FROM attempts WHERE id=$1", id).Scan(&assignmentID); err != nil {
		return nil, nil, worksheetError(err)
	}
	a, err := assignmentForActor(ctx, tx, actor, assignmentID)
	if err != nil {
		return nil, nil, err
	}
	attempt, err := scanAttempt(tx.QueryRow(ctx, "SELECT "+attemptColumns+" FROM attempts WHERE id=$1 FOR UPDATE", id))
	return attempt, a, err
}

func createAttempt(ctx context.Context, tx pgx.Tx, a *Assignment) (*Attempt, error) {
	var used int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM attempts WHERE assignment_id=$1", a.ID).Scan(&used); err != nil {
		return nil, err
	}
	if used >= a.MaxAttempts {
		return nil, ErrAttemptLimit
	}
	attempt, err := scanAttempt(tx.QueryRow(ctx, "INSERT INTO attempts(assignment_id,worksheet_id,attempt_no) SELECT $1,$2,COALESCE(MAX(attempt_no),0)+1 FROM attempts WHERE assignment_id=$1 RETURNING "+attemptColumns, a.ID, a.WorksheetID))
	if err != nil {
		return nil, err
	}
	_, err = tx.Exec(ctx, "INSERT INTO attempt_answers(attempt_id,worksheet_id,worksheet_item_id) SELECT $1,$2,id FROM worksheet_items WHERE worksheet_id=$2", attempt.ID, a.WorksheetID)
	if err != nil {
		return nil, err
	}
	return attempt, nil
}

func (db *DB) StartOrResumeAttempt(ctx context.Context, student, assignmentID int64) (*Attempt, error) {
	var result *Attempt
	err := db.learningTx(ctx, student, "student", func(tx pgx.Tx) error {
		a, err := assignmentForActor(ctx, tx, student, assignmentID)
		if err != nil {
			return err
		}
		if a.StudentID != student {
			return ErrNotFound
		}
		if err := runnableAssignment(ctx, tx, a); err != nil {
			return err
		}
		result, err = scanAttempt(tx.QueryRow(ctx, "SELECT "+attemptColumns+" FROM attempts WHERE assignment_id=$1 ORDER BY attempt_no DESC LIMIT 1", a.ID))
		if errors.Is(err, ErrNotFound) {
			result, err = createAttempt(ctx, tx, a)
			return err
		}
		if err != nil {
			return err
		}
		if result.Status != "draft" {
			result, err = createAttempt(ctx, tx, a)
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// ReopenAttempt creates or resumes a draft within the existing attempt limit.
func (db *DB) ReopenAttempt(ctx context.Context, teacher, assignmentID int64) (*Attempt, error) {
	var result *Attempt
	err := db.learningTx(ctx, teacher, "teacher", func(tx pgx.Tx) error {
		a, err := assignmentForActor(ctx, tx, teacher, assignmentID)
		if err != nil {
			return err
		}
		if a.AssignedBy != teacher {
			return ErrNotFound
		}
		if err := runnableAssignment(ctx, tx, a); err != nil {
			return err
		}
		result, err = scanAttempt(tx.QueryRow(ctx, "SELECT "+attemptColumns+" FROM attempts WHERE assignment_id=$1 AND status='draft'", a.ID))
		if err == nil {
			return nil
		}
		if !errors.Is(err, ErrNotFound) {
			return err
		}
		result, err = createAttempt(ctx, tx, a)
		return err
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (db *DB) GetAttempt(ctx context.Context, actor, id int64) (*Attempt, error) {
	var result *Attempt
	err := db.learningTx(ctx, actor, "", func(tx pgx.Tx) error { var err error; result, _, err = attemptForActor(ctx, tx, actor, id); return err })
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (db *DB) ListAssignmentAttempts(ctx context.Context, actor, assignmentID int64) ([]*Attempt, error) {
	result := make([]*Attempt, 0)
	err := db.learningTx(ctx, actor, "", func(tx pgx.Tx) error {
		if _, err := assignmentForActor(ctx, tx, actor, assignmentID); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, "SELECT "+attemptColumns+" FROM attempts WHERE assignment_id=$1 ORDER BY attempt_no", assignmentID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			a, err := scanAttempt(rows)
			if err != nil {
				return err
			}
			result = append(result, a)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
