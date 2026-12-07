package db

import (
	"context"
	"time"
)

func (db *DB) LessonTelegramRecipients(ctx context.Context, teacher, lesson, revision int64, now time.Time) ([]int64, error) {
	rows, err := db.Pool.Query(ctx, `
		SELECT s.telegram_id
		FROM lessons l
		JOIN lesson_participants lp ON lp.lesson_id = l.id
		JOIN users s ON s.id = lp.student_id AND s.role = 'student' AND s.status = 'active'
		JOIN teacher_students ts ON ts.student_id = s.id AND ts.teacher_id = l.teacher_id AND ts.status = 'active'
		WHERE l.id = $1 AND l.teacher_id = $2 AND l.revision = $3 AND l.start_at > $4
		  AND s.telegram_id IS NOT NULL AND s.telegram_reminders
		ORDER BY s.id`, lesson, teacher, revision, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var recipients []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		recipients = append(recipients, id)
	}
	return recipients, rows.Err()
}
