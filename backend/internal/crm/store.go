package crm

import (
	"context"
	"errors"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type Store struct{ DB *db.DB }

func storageError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return db.ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			return db.ErrConflict
		case "23503":
			return db.ErrNotFound
		case "23514", "22003", "22021", "22P02":
			return db.ErrValidation
		}
	}
	return err
}

func (s Store) SaveSettings(ctx context.Context, teacher int64, input Settings) error {
	if !withinMoney(input.MonthlyGoalMinor) || input.WeeklyGoalMinutes < 0 || input.WeeklyGoalMinutes > 10080 {
		return invalid("Проверьте цель по доходу и недельной нагрузке")
	}
	_, err := s.DB.Pool.Exec(ctx, `INSERT INTO crm_settings(teacher_id,monthly_goal_minor,weekly_goal_minutes)
VALUES($1,$2,$3) ON CONFLICT(teacher_id) DO UPDATE
SET monthly_goal_minor=EXCLUDED.monthly_goal_minor, weekly_goal_minutes=EXCLUDED.weekly_goal_minutes`,
		teacher, input.MonthlyGoalMinor, input.WeeklyGoalMinutes)
	return storageError(err)
}

func (s Store) Summary(ctx context.Context, teacher int64, period Period) (Summary, error) {
	result := Summary{Period: period}
	if err := period.Validate(); err != nil {
		return result, err
	}
	err := s.DB.Pool.QueryRow(ctx, `WITH ledger AS (
 SELECT COALESCE(sum(amount_minor) FILTER(WHERE kind='payment'),0)::bigint AS income,
        COALESCE(sum(amount_minor) FILTER(WHERE kind='expense'),0)::bigint AS expense,
        COALESCE(sum(amount_minor) FILTER(WHERE lesson_status='held'),0)::bigint AS charged,
        COALESCE(sum(duration_minutes) FILTER(WHERE lesson_status='held'),0) AS held,
        COALESCE(sum(duration_minutes) FILTER(WHERE lesson_status='planned'),0) AS planned,
        count(*) FILTER(WHERE lesson_status='held') AS lessons
 FROM crm_entries WHERE teacher_id=$1 AND voided_at IS NULL
 AND occurred_on BETWEEN $2::text::date AND $3::text::date
), students AS (
 SELECT count(*) AS active, COALESCE(sum(COALESCE(p.weekly_minutes,s.weekly_minutes)),0) AS weekly,
        COALESCE(round(sum(COALESCE(p.rate_kopecks,s.rate_minor)::numeric * COALESCE(p.weekly_minutes,s.weekly_minutes) * 4) / 60),0)::bigint AS plan
 FROM crm_students s LEFT JOIN journal_student_profiles p ON p.teacher_id=s.teacher_id AND p.student_id=s.platform_student_id
 WHERE s.teacher_id=$1 AND s.status='active'
), balances AS (
 SELECT sum(CASE WHEN kind='payment' THEN amount_minor ELSE -amount_minor END) AS balance
 FROM crm_entries WHERE teacher_id=$1 AND student_id IS NOT NULL AND voided_at IS NULL
 AND (kind='payment' OR lesson_status='held') AND occurred_on <= $3::text::date
 GROUP BY student_id
), totals AS (
 SELECT COALESCE(-sum(balance) FILTER(WHERE balance < 0),0)::bigint AS debt,
        COALESCE(sum(balance) FILTER(WHERE balance > 0),0)::bigint AS advance
 FROM balances
), weekly AS (
 SELECT COALESCE(jsonb_agg(jsonb_build_object('from', bucket.day::date, 'to', LEAST(bucket.day::date+6,$3::text::date),
    'income', data.income, 'expense', data.expense, 'held', data.held) ORDER BY bucket.day),'[]'::jsonb) AS series
 FROM generate_series($2::text::date::timestamp,$3::text::date::timestamp,interval '7 days') bucket(day)
 CROSS JOIN LATERAL (
    SELECT COALESCE(sum(amount_minor) FILTER (WHERE kind='payment'),0)::bigint AS income,
           COALESCE(sum(amount_minor) FILTER (WHERE kind='expense'),0)::bigint AS expense,
           count(*) FILTER (WHERE lesson_status='held') AS held
    FROM crm_entries WHERE teacher_id=$1 AND voided_at IS NULL
      AND occurred_on BETWEEN bucket.day::date AND LEAST(bucket.day::date+6,$3::text::date)
 ) data
)
SELECT income,expense,income-expense,charged,held,planned,lessons,active,weekly,plan,
       round((income-expense)::numeric * 60 / NULLIF(held,0))::bigint,
       debt,advance,COALESCE(cfg.monthly_goal_minor,0),COALESCE(cfg.weekly_goal_minutes,0),series
FROM ledger CROSS JOIN students CROSS JOIN totals CROSS JOIN weekly LEFT JOIN crm_settings cfg ON cfg.teacher_id=$1`,
		teacher, period.From, period.To).Scan(&result.IncomeMinor, &result.ExpenseMinor, &result.NetMinor,
		&result.ChargedMinor, &result.HeldMinutes, &result.PlannedMinutes, &result.HeldLessons, &result.ActiveStudents,
		&result.WeeklyMinutes, &result.MonthlyPlanMinor, &result.EffectiveRateMinor, &result.DebtMinor, &result.AdvanceMinor,
		&result.MonthlyGoalMinor, &result.WeeklyGoalMinutes, &result.Weeks)
	return result, storageError(err)
}
