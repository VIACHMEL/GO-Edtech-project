package db

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

type Lesson struct {
	StartedAt     *time.Time          `json:"started_at,omitempty"`
	Participants  []LessonParticipant `json:"participants,omitempty"`
	ID            int64               `json:"id"`
	Title         string              `json:"title"`
	StartAt       time.Time           `json:"start_at"`
	EndAt         time.Time           `json:"end_at"`
	StudentID     *int64              `json:"student_id,omitempty"`
	GroupID       *int64              `json:"group_id,omitempty"`
	RecipientName string              `json:"recipient_name,omitempty"`
	Revision      int64               `json:"revision,omitempty"`
	TeacherName   string              `json:"teacher_name,omitempty"`
	Individual    bool                `json:"individual"`
}

type LessonInput struct {
	Title            string    `json:"title"`
	StartAt          time.Time `json:"start_at"`
	EndAt            time.Time `json:"end_at"`
	StudentID        *int64    `json:"student_id"`
	GroupID          *int64    `json:"group_id"`
	ExpectedRevision *int64    `json:"expected_revision"`
}

const teacherLessonQuery = `SELECT l.id, l.title, l.start_at, l.end_at,
	l.student_id, l.group_id, COALESCE(s.name, g.name), l.revision,
    CASE WHEN l.group_id IS NOT NULL THEN (SELECT jsonb_agg(jsonb_build_object('id',learner.id,'name',learner.name) ORDER BY learner.name,learner.id) ` + activeLessonLearners + `) END, l.student_id IS NOT NULL, l.started_at
	FROM lessons l
	LEFT JOIN users s ON s.id=l.student_id
	LEFT JOIN groups g ON g.id=l.group_id`

func scanLesson(row pgx.Row, teacher bool) (Lesson, error) {
	var lesson Lesson
	fields := []any{&lesson.ID, &lesson.Title, &lesson.StartAt, &lesson.EndAt}
	if teacher {
		fields = append(fields, &lesson.StudentID, &lesson.GroupID, &lesson.RecipientName, &lesson.Revision, &lesson.Participants)
	} else {
		fields = append(fields, &lesson.TeacherName)
	}
	fields = append(fields, &lesson.Individual, &lesson.StartedAt)
	if err := row.Scan(fields...); err != nil {
		return Lesson{}, worksheetError(err)
	}
	lesson.StartAt = lesson.StartAt.UTC()
	lesson.EndAt = lesson.EndAt.UTC()
	return lesson, nil
}

func (db *DB) ListTeacherLessons(ctx context.Context, teacher int64, from, to time.Time) ([]Lesson, error) {
	const query = teacherLessonQuery + ` WHERE l.teacher_id=$1
		AND l.end_at > $2 AND l.start_at < $3 ORDER BY l.start_at,l.id`
	return db.listLessons(ctx, teacher, "teacher", from, to, query)
}

func (db *DB) ListStudentLessons(ctx context.Context, student int64, from, to time.Time) ([]Lesson, error) {
	const query = `SELECT l.id, l.title, l.start_at, l.end_at, t.name, l.student_id IS NOT NULL, l.started_at
		FROM lesson_participants p JOIN lessons l ON l.id=p.lesson_id
		JOIN users t ON t.id=l.teacher_id
		JOIN teacher_students ts ON ts.teacher_id=l.teacher_id AND ts.student_id=p.student_id AND ts.status='active'
		WHERE p.student_id=$1 AND l.end_at > $2 AND l.start_at < $3
		ORDER BY l.start_at,l.id`
	return db.listLessons(ctx, student, "student", from, to, query)
}

func (db *DB) listLessons(ctx context.Context, actor int64, role string, from, to time.Time, query string) ([]Lesson, error) {
	if !from.Before(to) {
		return nil, ErrValidation
	}
	result := make([]Lesson, 0)
	err := db.learningTx(ctx, actor, role, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, query, actor, from, to)
		if err != nil {
			return err
		}
		result, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Lesson, error) {
			return scanLesson(row, role == "teacher")
		})
		return err
	})
	return result, err
}

func (db *DB) GetTeacherLesson(ctx context.Context, teacher, id int64) (Lesson, error) {
	var lesson Lesson
	err := db.learningTx(ctx, teacher, "teacher", func(tx pgx.Tx) error {
		var err error
		lesson, err = getTeacherLesson(ctx, tx, teacher, id)
		return err
	})
	return lesson, err
}

func getTeacherLesson(ctx context.Context, tx pgx.Tx, teacher, id int64) (Lesson, error) {
	return scanLesson(tx.QueryRow(ctx, teacherLessonQuery+" WHERE l.teacher_id=$1 AND l.id=$2", teacher, id), true)
}

func (db *DB) CreateLesson(ctx context.Context, teacher int64, input LessonInput) (Lesson, error) {
	return db.saveLesson(ctx, teacher, 0, input)
}

func (db *DB) UpdateLesson(ctx context.Context, teacher, id int64, input LessonInput) (Lesson, error) {
	if id <= 0 {
		return Lesson{}, ErrValidation
	}
	return db.saveLesson(ctx, teacher, id, input)
}

func (db *DB) saveLesson(ctx context.Context, teacher, id int64, input LessonInput) (Lesson, error) {
	input.Title = strings.TrimSpace(input.Title)
	input.StartAt = input.StartAt.UTC().Truncate(time.Microsecond)
	input.EndAt = input.EndAt.UTC().Truncate(time.Microsecond)
	if input.Title == "" || utf8.RuneCountInString(input.Title) > 120 || strings.ContainsRune(input.Title, 0) ||
		input.StartAt.IsZero() || input.StartAt.Year() < 1 || input.EndAt.Year() > 9999 || !input.StartAt.Before(input.EndAt) {
		return Lesson{}, ErrValidation
	}
	if (input.StudentID == nil) == (input.GroupID == nil) ||
		input.StudentID != nil && *input.StudentID <= 0 || input.GroupID != nil && *input.GroupID <= 0 {
		return Lesson{}, ErrValidation
	}
	if id == 0 && input.ExpectedRevision != nil || id != 0 && (input.ExpectedRevision == nil || *input.ExpectedRevision <= 0) {
		return Lesson{}, ErrValidation
	}

	var lesson Lesson
	err := db.learningTx(ctx, teacher, "teacher", func(tx pgx.Tx) error {
		replaceParticipants := true
		if id != 0 {
			var revision int64
			var student, group *int64
			var started bool
			err := tx.QueryRow(ctx, `SELECT revision, student_id, group_id, started_at IS NOT NULL FROM lessons
				WHERE teacher_id=$1 AND id=$2 FOR UPDATE`, teacher, id).Scan(&revision, &student, &group, &started)
			if err != nil {
				return err
			}
			if revision != *input.ExpectedRevision {
				return ErrRevisionConflict
			}
			// Retain the original snapshot even when its recipient is no longer selectable.
			replaceParticipants = !(student != nil && input.StudentID != nil && *student == *input.StudentID ||
				group != nil && input.GroupID != nil && *group == *input.GroupID)
			if started && replaceParticipants {
				return ErrConflict
			}
		}
		var participants []int64
		var err error
		if replaceParticipants {
			participants, err = lessonRecipients(ctx, tx, teacher, input)
			if err != nil {
				return err
			}
		}
		if id == 0 {
			err = tx.QueryRow(ctx, `INSERT INTO lessons(teacher_id,title,start_at,end_at,student_id,group_id)
				VALUES($1,$2,$3,$4,$5,$6) RETURNING id`,
				teacher, input.Title, input.StartAt, input.EndAt, input.StudentID, input.GroupID).Scan(&id)
		} else {
			_, err = tx.Exec(ctx, `UPDATE lessons SET title=$2,start_at=$3,end_at=$4,
				student_id=$5,group_id=$6,revision=revision+1 WHERE id=$1`,
				id, input.Title, input.StartAt, input.EndAt, input.StudentID, input.GroupID)
		}
		if err != nil {
			return err
		}
		if replaceParticipants {
			if input.ExpectedRevision != nil {
				if _, err := tx.Exec(ctx, "DELETE FROM lesson_preparation WHERE lesson_id=$1", id); err != nil {
					return err
				}
			}
			if _, err := tx.Exec(ctx, "DELETE FROM lesson_participants WHERE lesson_id=$1", id); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO lesson_participants(lesson_id,student_id)
				SELECT $1, member FROM unnest($2::bigint[]) AS member`, id, participants); err != nil {
				return err
			}
		}
		lesson, err = getTeacherLesson(ctx, tx, teacher, id)
		return err
	})
	return lesson, err
}

func lessonRecipients(ctx context.Context, tx pgx.Tx, teacher int64, input LessonInput) ([]int64, error) {
	if input.StudentID != nil {
		var id int64
		err := tx.QueryRow(ctx, `SELECT s.id FROM users s JOIN teacher_students ts ON ts.student_id=s.id
			WHERE s.id=$1 AND s.role='student' AND s.status='active'
			AND ts.teacher_id=$2 AND ts.status='active' FOR SHARE OF s,ts`, *input.StudentID, teacher).Scan(&id)
		if err != nil {
			return nil, err
		}
		return []int64{id}, nil
	}
	var group int64
	err := tx.QueryRow(ctx, `SELECT id FROM groups WHERE id=$1 AND teacher_id=$2
		AND status='active' FOR SHARE`, *input.GroupID, teacher).Scan(&group)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT s.id FROM group_members gm JOIN users s ON s.id=gm.student_id
		JOIN teacher_students ts ON ts.teacher_id=$2 AND ts.student_id=s.id AND ts.status='active'
		WHERE gm.group_id=$1 AND s.role='student' AND s.status='active'
		ORDER BY s.id FOR SHARE OF s,ts,gm`, group, teacher)
	if err != nil {
		return nil, err
	}
	participants, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return nil, err
	}
	if len(participants) == 0 {
		return nil, ErrValidation
	}
	return participants, nil
}
