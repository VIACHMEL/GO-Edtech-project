package db

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

type DashboardDay struct {
	Day   string `json:"day"`
	Count int    `json:"count"`
}

type TeacherDashboard struct {
	Pending  int            `json:"pending"`
	Activity []DashboardDay `json:"activity"`
}

func (db *DB) TeacherDashboard(ctx context.Context, teacher int64, today time.Time) (TeacherDashboard, error) {
	result := TeacherDashboard{Activity: []DashboardDay{}}
	err := db.learningTx(ctx, teacher, "teacher", func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			WITH visible AS (
				SELECT p.status, p.submitted_at,
					row_number() OVER (PARTITION BY a.id ORDER BY p.attempt_no DESC) AS attempt_order
				FROM assignments a JOIN attempts p ON p.assignment_id=a.id
				JOIN teacher_students s ON s.teacher_id=a.assigned_by AND s.student_id=a.student_id AND s.status='active'
				WHERE a.assigned_by=$1 AND a.lesson_id IS NULL
			), daily AS (
				SELECT (submitted_at AT TIME ZONE 'Europe/Moscow')::date AS day, count(*) AS count
				FROM visible WHERE status IN ('submitted', 'reviewed')
				  AND submitted_at >= (($2::date-6)::timestamp AT TIME ZONE 'Europe/Moscow')
				  AND submitted_at < (($2::date+1)::timestamp AT TIME ZONE 'Europe/Moscow')
				GROUP BY 1
			), days AS (
				SELECT $2::date-i AS day FROM generate_series(0,6) AS i
			)
			SELECT (SELECT count(*) FROM visible WHERE attempt_order=1 AND status='submitted'),
			       jsonb_agg(jsonb_build_object('day', days.day, 'count', coalesce(daily.count, 0)) ORDER BY days.day)
			FROM days LEFT JOIN daily USING(day)
		`, teacher, today.Format(time.DateOnly)).Scan(&result.Pending, &result.Activity)
	})
	return result, err
}
