package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

type LessonParticipant struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type LessonActivity struct {
	StudentID    int64  `json:"student_id"`
	Status       string `json:"status"`
	AssignmentID int64  `json:"assignment_id"`
	WorksheetID  int64  `json:"worksheet_id"`
	AttemptID    int64  `json:"attempt_id"`
	TaskID       *int64 `json:"task_id,omitempty"`
	Title        string `json:"title"`
	TaskCount    int    `json:"task_count"`
	StudentName  string `json:"student_name,omitempty"`
}

type PreparedMaterial struct {
	ID        int64  `json:"id"`
	StudentID int64  `json:"student_id,omitempty"`
	Title     string `json:"title"`
}
type LessonRoom struct {
	Prepared     []PreparedMaterial  `json:"prepared,omitempty"`
	Participants []LessonParticipant `json:"participants,omitempty"`
	ID           int64               `json:"id"`
	Title        string              `json:"title"`
	Participant  string              `json:"participant"`
	Individual   bool                `json:"individual"`
	StartAt      time.Time           `json:"start_at"`
	EndAt        time.Time           `json:"end_at"`
	StartedAt    *time.Time          `json:"started_at"`
	Activities   []LessonActivity    `json:"activities"`
}

type LessonActivityInput struct {
	StudentID   int64 `json:"student_id,omitempty"`
	WorksheetID int64 `json:"worksheet_id"`
	TaskID      int64 `json:"task_id"`
}

const activeLessonLearners = `FROM lesson_participants lp
	JOIN users learner ON learner.id=lp.student_id AND learner.status='active' AND learner.role='student'
	JOIN teacher_students ts ON ts.student_id=learner.id AND ts.teacher_id=l.teacher_id AND ts.status='active'
	WHERE lp.lesson_id=l.id`

const lessonRoomQuery = `SELECT l.id,l.title,
	CASE WHEN $3='teacher' THEN COALESCE(s.name,g.name,'') ELSE t.name END,
	l.start_at,l.end_at,l.started_at,l.student_id IS NOT NULL
	FROM lessons l
	JOIN users t ON t.id=l.teacher_id AND t.status='active' AND t.role='teacher'
	LEFT JOIN users s ON s.id=l.student_id
	LEFT JOIN groups g ON g.id=l.group_id
	WHERE l.id=$1 AND (
		($3='teacher' AND t.id=$2 AND (l.group_id IS NOT NULL OR EXISTS (
			SELECT 1 ` + activeLessonLearners + ` AND learner.id=l.student_id)))
		OR ($3='student' AND EXISTS (SELECT 1 ` + activeLessonLearners + ` AND learner.id=$2)))`

func authorizedLessonRoom(ctx context.Context, tx pgx.Tx, actor, id int64, role string, lock bool) (LessonRoom, error) {
	query := lessonRoomQuery
	if lock {
		query += " FOR UPDATE OF l"
	}
	room := LessonRoom{Activities: []LessonActivity{}}
	err := tx.QueryRow(ctx, query, id, actor, role).Scan(&room.ID, &room.Title, &room.Participant,
		&room.StartAt, &room.EndAt, &room.StartedAt, &room.Individual)
	return room, err
}

func lessonLearners(ctx context.Context, tx pgx.Tx, lesson int64) ([]int64, error) {
	rows, err := tx.Query(ctx, `SELECT learner.id FROM lessons l JOIN LATERAL
		(SELECT learner.id `+activeLessonLearners+` ORDER BY learner.id FOR SHARE OF lp,learner,ts) learner ON true
		WHERE l.id=$1 ORDER BY learner.id`, lesson)
	if err != nil {
		return nil, err
	}
	students, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err == nil && len(students) == 0 {
		return nil, fmt.Errorf("%w: в занятии нет доступных участников", ErrConflict)
	}
	return students, err
}

const activityQuery = `SELECT a.id,a.worksheet_id,p.id,a.lesson_task_id,w.title,
	(SELECT count(*) FROM worksheet_items i WHERE i.worksheet_id=w.id),
	CASE WHEN $2='teacher' AND l.group_id IS NOT NULL THEN s.name ELSE '' END,s.id,p.status
	FROM assignments a JOIN worksheets w ON w.id=a.worksheet_id
	JOIN lessons l ON l.id=a.lesson_id AND l.teacher_id=a.assigned_by
	JOIN lesson_participants lp ON lp.lesson_id=l.id AND lp.student_id=a.student_id
	JOIN users s ON s.id=lp.student_id AND s.status='active' AND s.role='student'
	JOIN teacher_students ts ON ts.student_id=s.id AND ts.teacher_id=l.teacher_id AND ts.status='active'
	JOIN LATERAL (SELECT id,status FROM attempts WHERE assignment_id=a.id ORDER BY attempt_no DESC LIMIT 1) p ON true
	WHERE a.lesson_id=$1 AND (($2='teacher' AND l.teacher_id=$3) OR ($2='student' AND a.student_id=$3))`

func (db *DB) GetLessonRoom(ctx context.Context, actor, id int64, role string) (LessonRoom, error) {
	var room LessonRoom
	err := db.learningTx(ctx, actor, role, func(tx pgx.Tx) error {
		var err error
		room, err = authorizedLessonRoom(ctx, tx, actor, id, role, false)
		if err != nil {
			return err
		}
		if role == "teacher" && !room.Individual {
			rows, e := tx.Query(ctx, `SELECT r.id,r.name FROM lessons l JOIN LATERAL (SELECT learner.id,learner.name `+activeLessonLearners+`) r ON true WHERE l.id=$1 ORDER BY r.name,r.id`, id)
			if e != nil {
				return e
			}
			room.Participants, e = pgx.CollectRows(rows, pgx.RowToStructByPos[LessonParticipant])
			if e != nil {
				return e
			}
		}
		if room.StartedAt == nil {
			if role == "teacher" {
				rows, err := tx.Query(ctx, `SELECT p.id,COALESCE(p.student_id,0),COALESCE(w.title,'Задание № '||t.task_number::text)
                    FROM lesson_preparation p LEFT JOIN worksheets w ON w.id=p.worksheet_id
                    LEFT JOIN tasks t ON t.id=p.task_id WHERE p.lesson_id=$1 ORDER BY p.id`, id)
				if err != nil {
					return err
				}
				room.Prepared, err = pgx.CollectRows(rows, pgx.RowToStructByPos[PreparedMaterial])
				return err
			}
			return err
		}
		rows, err := tx.Query(ctx, activityQuery+" ORDER BY a.id", id, role, actor)
		if err != nil {
			return err
		}
		room.Activities, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (LessonActivity, error) {
			return scanLessonActivity(row)
		})
		return err
	})
	return room, err
}

func scanLessonActivity(row pgx.Row) (LessonActivity, error) {
	var item LessonActivity
	err := row.Scan(&item.AssignmentID, &item.WorksheetID, &item.AttemptID, &item.TaskID, &item.Title, &item.TaskCount, &item.StudentName, &item.StudentID, &item.Status)
	return item, err
}

func (db *DB) StartLesson(ctx context.Context, teacher, id int64) error {
	return db.learningTx(ctx, teacher, "teacher", func(tx pgx.Tx) error {
		room, err := authorizedLessonRoom(ctx, tx, teacher, id, "teacher", true)
		if err != nil || room.StartedAt != nil {
			return err
		}
		if _, err := lessonLearners(ctx, tx, id); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT COALESCE(student_id,0),COALESCE(worksheet_id,0),COALESCE(task_id,0)
            FROM lesson_preparation WHERE lesson_id=$1 ORDER BY id`, id)
		if err != nil {
			return err
		}
		prepared, err := pgx.CollectRows(rows, pgx.RowToStructByPos[LessonActivityInput])
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "UPDATE lessons SET started_at=now(), revision=revision+1 WHERE id=$1", id); err != nil {
			return err
		}
		for _, in := range prepared {
			var out LessonActivity
			if err = issueLessonActivity(ctx, tx, teacher, id, in, &out); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, "DELETE FROM lesson_preparation WHERE lesson_id=$1", id)
		return err
	})
}

func (db *DB) AddLessonActivity(ctx context.Context, teacher, id int64, in LessonActivityInput) (LessonActivity, error) {
	if in.StudentID < 0 || in.TaskID < 0 || in.WorksheetID < 0 || (in.TaskID == 0) == (in.WorksheetID == 0) {
		return LessonActivity{}, ErrValidation
	}
	var activity LessonActivity
	err := db.learningTx(ctx, teacher, "teacher", func(tx pgx.Tx) error {
		room, err := authorizedLessonRoom(ctx, tx, teacher, id, "teacher", true)
		if err != nil {
			return err
		}
		if room.StartedAt == nil {
			return fmt.Errorf("%w: сначала начните занятие", ErrConflict)
		}
		return issueLessonActivity(ctx, tx, teacher, id, in, &activity)
	})
	return activity, err
}

func issueLessonActivity(ctx context.Context, tx pgx.Tx, teacher, id int64, in LessonActivityInput, out *LessonActivity) error {
	students, err := lessonLearners(ctx, tx, id)
	if err != nil {
		return err
	}
	if in.StudentID != 0 {
		found := false
		for _, member := range students {
			if member == in.StudentID {
				found = true
				break
			}
		}
		if !found {
			return ErrNotFound
		}
		students = []int64{in.StudentID}
	}
	worksheet, distribution, err := lessonActivityDistribution(ctx, tx, teacher, id, in)
	if err != nil {
		return err
	}
	for _, student := range students {
		row := tx.QueryRow(ctx, `INSERT INTO assignments
				(worksheet_id,student_id,assigned_by,distribution_id,lesson_id,lesson_task_id)
				VALUES($1,$2,$3,$4,$5,NULLIF($6::bigint,0)) ON CONFLICT(distribution_id,student_id) DO NOTHING
				RETURNING `+assignmentColumns, worksheet, student, teacher, distribution, id, in.TaskID)
		assignment, err := scanAssignment(row, false)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		if _, err := createAttempt(ctx, tx, assignment); err != nil {
			return err
		}
	}
	*out, err = scanLessonActivity(tx.QueryRow(ctx, activityQuery+" AND a.distribution_id=$4 AND ($5::bigint=0 OR a.student_id=$5) ORDER BY a.id LIMIT 1",
		id, "teacher", teacher, distribution, in.StudentID))
	return err
}

// The lesson row is locked before resolving the distribution and issuing attempts.
func lessonActivityDistribution(ctx context.Context, tx pgx.Tx, teacher, lesson int64, input LessonActivityInput) (int64, string, error) {
	var worksheet int64
	var distribution string
	err := tx.QueryRow(ctx, `SELECT worksheet_id,distribution_id::text FROM assignments
		WHERE lesson_id=$1 AND (($2::bigint<>0 AND worksheet_id=$2) OR ($3::bigint<>0 AND lesson_task_id=$3))
		ORDER BY id LIMIT 1`, lesson, input.WorksheetID, input.TaskID).Scan(&worksheet, &distribution)
	if !errors.Is(err, pgx.ErrNoRows) {
		return worksheet, distribution, err
	}
	if input.TaskID != 0 {
		worksheet, err = createLessonWorksheet(ctx, tx, teacher, input.TaskID)
	} else {
		err = tx.QueryRow(ctx, `SELECT w.id FROM worksheets w
			WHERE w.id=$1 AND w.teacher_id=$2 AND w.status='published'
			AND NOT EXISTS(SELECT 1 FROM assignments a WHERE a.worksheet_id=w.id AND a.lesson_task_id IS NOT NULL)
			FOR SHARE`, input.WorksheetID, teacher).Scan(&worksheet)
	}
	if err != nil {
		return 0, "", err
	}
	err = tx.QueryRow(ctx, "SELECT gen_random_uuid()::text").Scan(&distribution)
	return worksheet, distribution, err
}

func createLessonWorksheet(ctx context.Context, tx pgx.Tx, teacher, task int64) (int64, error) {
	var subject string
	var version int64
	var number int
	if err := tx.QueryRow(ctx, `SELECT subject, current_version_id, task_number FROM tasks
		WHERE id=$1 AND current_version_id IS NOT NULL FOR SHARE`, task).Scan(&subject, &version, &number); err != nil {
		return 0, err
	}
	w, err := scanWorksheet(tx.QueryRow(ctx, "INSERT INTO worksheets(teacher_id,title,subject) VALUES($1,$2,$3) RETURNING "+worksheetColumns,
		teacher, fmt.Sprintf("Задание № %d · ID %d", number, task), subject))
	if err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO worksheet_items(worksheet_id,task_version_id,position,max_score) VALUES($1,$2,1,1)`, w.ID, version); err != nil {
		return 0, err
	}
	return w.ID, publishWorksheet(ctx, tx, w)
}

// PrepareLessonMaterial edits the private plan only; it never creates assignments.
func (db *DB) PrepareLessonMaterial(ctx context.Context, teacher, id, remove int64, in LessonActivityInput) error {
	return db.learningTx(ctx, teacher, "teacher", func(tx pgx.Tx) error {
		room, err := authorizedLessonRoom(ctx, tx, teacher, id, "teacher", true)
		if err != nil {
			return err
		}
		if room.StartedAt != nil {
			return ErrConflict
		}
		if remove > 0 {
			res, err := tx.Exec(ctx, "DELETE FROM lesson_preparation WHERE id=$1 AND lesson_id=$2", remove, id)
			if err == nil && res.RowsAffected() == 0 {
				return ErrNotFound
			}
			return err
		}
		if in.StudentID < 0 || in.TaskID < 0 || in.WorksheetID < 0 || (in.TaskID == 0) == (in.WorksheetID == 0) {
			return ErrValidation
		}
		var valid bool
		if err = tx.QueryRow(ctx, `SELECT ($3::bigint=0 OR EXISTS(SELECT 1 FROM lessons l WHERE l.id=$1 AND EXISTS(SELECT 1 `+activeLessonLearners+` AND learner.id=$3))) AND
            (( $4::bigint>0 AND EXISTS(SELECT 1 FROM worksheets w WHERE w.id=$4 AND w.teacher_id=$2 AND w.status='published'
                AND NOT EXISTS(SELECT 1 FROM assignments a WHERE a.worksheet_id=w.id AND a.lesson_task_id IS NOT NULL))) OR
             ($5::bigint>0 AND EXISTS(SELECT 1 FROM tasks t WHERE t.id=$5 AND t.current_version_id IS NOT NULL)))`,
			id, teacher, in.StudentID, in.WorksheetID, in.TaskID).Scan(&valid); err != nil {
			return err
		}
		if !valid {
			return ErrNotFound
		}
		_, err = tx.Exec(ctx, `INSERT INTO lesson_preparation(lesson_id,student_id,worksheet_id,task_id)
            VALUES($1,NULLIF($2::bigint,0),NULLIF($3::bigint,0),NULLIF($4::bigint,0)) ON CONFLICT DO NOTHING`,
			id, in.StudentID, in.WorksheetID, in.TaskID)
		return err
	})
}
