package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

type LessonActivity struct {
	AssignmentID int64  `json:"assignment_id"`
	WorksheetID  int64  `json:"worksheet_id"`
	AttemptID    int64  `json:"attempt_id"`
	TaskID       *int64 `json:"task_id,omitempty"`
	Title        string `json:"title"`
	TaskCount    int    `json:"task_count"`
}

type LessonRoom struct {
	ID          int64            `json:"id"`
	Title       string           `json:"title"`
	Participant string           `json:"participant"`
	StartAt     time.Time        `json:"start_at"`
	EndAt       time.Time        `json:"end_at"`
	StartedAt   *time.Time       `json:"started_at"`
	Activities  []LessonActivity `json:"activities"`
}

type LessonActivityInput struct {
	WorksheetID int64 `json:"worksheet_id"`
	TaskID      int64 `json:"task_id"`
}

const lessonRoomQuery = `SELECT l.id, l.title, CASE WHEN $3='teacher' THEN s.name ELSE t.name END,
	l.start_at,l.end_at,l.started_at,t.id,s.id
	FROM lessons l
	JOIN lesson_participants lp ON lp.lesson_id=l.id AND lp.student_id=l.student_id
	JOIN users s ON s.id=lp.student_id AND s.status='active' AND s.role='student'
	JOIN users t ON t.id=l.teacher_id AND t.status='active' AND t.role='teacher'
	JOIN teacher_students ts ON ts.student_id=s.id AND ts.teacher_id=t.id AND ts.status='active'
	WHERE l.id=$1 AND (($3='teacher' AND t.id=$2) OR ($3='student' AND s.id=$2))`

func authorizedLessonRoom(ctx context.Context, tx pgx.Tx, actor, id int64, role string, lock bool) (LessonRoom, int64, int64, error) {
	query := lessonRoomQuery
	if lock {
		query += " FOR UPDATE OF l FOR SHARE OF s,t,ts"
	}
	room := LessonRoom{Activities: []LessonActivity{}}
	var teacher, student int64
	err := tx.QueryRow(ctx, query, id, actor, role).Scan(&room.ID, &room.Title, &room.Participant,
		&room.StartAt, &room.EndAt, &room.StartedAt, &teacher, &student)
	return room, teacher, student, err
}

const activityQuery = `SELECT a.id,a.worksheet_id,p.id,a.lesson_task_id,w.title,
	(SELECT count(*) FROM worksheet_items i WHERE i.worksheet_id=w.id)
	FROM assignments a JOIN worksheets w ON w.id=a.worksheet_id
	JOIN LATERAL (SELECT id FROM attempts WHERE assignment_id=a.id ORDER BY attempt_no DESC LIMIT 1) p ON true
	WHERE a.lesson_id=$1`

func (db *DB) GetLessonRoom(ctx context.Context, actor, id int64, role string) (LessonRoom, error) {
	var room LessonRoom
	err := db.learningTx(ctx, actor, role, func(tx pgx.Tx) error {
		var err error
		room, _, _, err = authorizedLessonRoom(ctx, tx, actor, id, role, false)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, activityQuery+" ORDER BY a.id", id)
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
	err := row.Scan(&item.AssignmentID, &item.WorksheetID, &item.AttemptID, &item.TaskID, &item.Title, &item.TaskCount)
	return item, err
}

func (db *DB) StartLesson(ctx context.Context, teacher, id int64) error {
	return db.learningTx(ctx, teacher, "teacher", func(tx pgx.Tx) error {
		room, _, _, err := authorizedLessonRoom(ctx, tx, teacher, id, "teacher", true)
		if err != nil || room.StartedAt != nil {
			return err
		}
		_, err = tx.Exec(ctx, "UPDATE lessons SET started_at=now(), revision=revision+1 WHERE id=$1", id)
		return err
	})
}

func (db *DB) AddLessonActivity(ctx context.Context, teacher, id int64, in LessonActivityInput) (LessonActivity, error) {
	if in.TaskID < 0 || in.WorksheetID < 0 || (in.TaskID == 0) == (in.WorksheetID == 0) {
		return LessonActivity{}, ErrValidation
	}
	var activity LessonActivity
	err := db.learningTx(ctx, teacher, "teacher", func(tx pgx.Tx) error {
		room, _, student, err := authorizedLessonRoom(ctx, tx, teacher, id, "teacher", true)
		if err != nil {
			return err
		}
		if room.StartedAt == nil {
			return fmt.Errorf("%w: сначала начните занятие", ErrConflict)
		}
		row := tx.QueryRow(ctx, activityQuery+` AND (($2::bigint<>0 AND a.worksheet_id=$2)
			OR ($3::bigint<>0 AND a.lesson_task_id=$3))`, id, in.WorksheetID, in.TaskID)
		activity, err = scanLessonActivity(row)
		if err == nil || !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		worksheetID := in.WorksheetID
		if in.TaskID != 0 {
			worksheetID, err = createLessonWorksheet(ctx, tx, teacher, in.TaskID)
		} else {
			err = tx.QueryRow(ctx, `SELECT w.id FROM worksheets w
				WHERE w.id=$1 AND w.teacher_id=$2 AND w.status='published'
				AND NOT EXISTS(SELECT 1 FROM assignments a WHERE a.worksheet_id=w.id AND a.lesson_task_id IS NOT NULL)
				FOR SHARE`, worksheetID, teacher).Scan(&worksheetID)
		}
		if err != nil {
			return err
		}
		assignment, err := scanAssignment(tx.QueryRow(ctx, `INSERT INTO assignments
			(worksheet_id,student_id,assigned_by,distribution_id,lesson_id,lesson_task_id)
			VALUES($1,$2,$3,gen_random_uuid(),$4,NULLIF($5::bigint,0)) RETURNING `+assignmentColumns,
			worksheetID, student, teacher, id, in.TaskID), false)
		if err != nil {
			return err
		}
		if _, err := createAttempt(ctx, tx, assignment); err != nil {
			return err
		}
		activity, err = scanLessonActivity(tx.QueryRow(ctx, activityQuery+" AND a.id=$2", id, assignment.ID))
		return err
	})
	return activity, err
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
