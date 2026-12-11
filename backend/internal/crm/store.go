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
	if !withinMoney(input.MonthlyGoalMinor) || input.WeeklyGoalMinutes < 0 || input.WeeklyGoalMinutes > 10080 ||
		(input.ExpenseBudgetMinor != nil && !withinMoney(*input.ExpenseBudgetMinor)) {
		return invalid("Проверьте цели по доходу и нагрузке и бюджет расходов")
	}
	_, err := s.DB.Pool.Exec(ctx, `INSERT INTO crm_settings(teacher_id,monthly_goal_minor,weekly_goal_minutes,expense_budget_minor)
VALUES($1,$2,$3,NULLIF($4,0)) ON CONFLICT(teacher_id) DO UPDATE
SET monthly_goal_minor=EXCLUDED.monthly_goal_minor, weekly_goal_minutes=EXCLUDED.weekly_goal_minutes,
    expense_budget_minor=CASE WHEN $4::bigint IS NULL THEN crm_settings.expense_budget_minor ELSE EXCLUDED.expense_budget_minor END`,
		teacher, input.MonthlyGoalMinor, input.WeeklyGoalMinutes, input.ExpenseBudgetMinor)
	return storageError(err)
}

func (s Store) Summary(ctx context.Context, teacher int64, period Period) (Summary, error) {
	result := Summary{Period: period}
	if err := period.Validate(); err != nil {
		return result, err
	}
	err := s.DB.Pool.QueryRow(ctx, `WITH records AS MATERIALIZED (
 SELECT * FROM crm_entries WHERE teacher_id=$1 AND voided_at IS NULL
   AND occurred_on BETWEEN $2::text::date AND $3::text::date
), ledger AS (
 SELECT COALESCE(sum(amount_minor) FILTER(WHERE kind='payment'),0)::bigint AS income,
        COALESCE(sum(amount_minor) FILTER(WHERE kind='expense'),0)::bigint AS expense,
        COALESCE(sum(amount_minor) FILTER(WHERE lesson_status='held'),0)::bigint AS charged,
        COALESCE(sum(duration_minutes) FILTER(WHERE lesson_status='held'),0) AS held,
        COALESCE(sum(duration_minutes) FILTER(WHERE lesson_status='planned'),0) AS planned,
        count(*) FILTER(WHERE lesson_status='held') AS lessons,
        count(*) FILTER(WHERE lesson_status='planned') AS planned_lessons,
        count(*) FILTER(WHERE lesson_status='canceled') AS canceled_lessons,
        count(*) FILTER(WHERE kind='payment') AS payments,
        COALESCE(round(avg(amount_minor) FILTER(WHERE kind='payment')),0)::bigint AS average_payment,
        COALESCE(sum(amount_minor) FILTER(WHERE lesson_status='planned'),0)::bigint AS planned_minor,
        COALESCE(sum(amount_minor) FILTER(WHERE expense_type='recurring'),0)::bigint AS recurring,
        COALESCE(sum(amount_minor) FILTER(WHERE expense_type='one_time'),0)::bigint AS one_time
 FROM records
), students AS (
 SELECT count(*) FILTER(WHERE s.status='active') AS active,
        count(*) FILTER(WHERE s.status='paused') AS paused,
        count(*) AS total,
        count(*) FILTER(WHERE COALESCE(s.started_on,(s.created_at AT TIME ZONE 'Europe/Moscow')::date)
                           BETWEEN $2::text::date AND $3::text::date) AS new,
        COALESCE(sum(COALESCE(p.weekly_minutes,s.weekly_minutes)) FILTER(WHERE s.status='active'),0) AS weekly,
        COALESCE(round(sum(COALESCE(p.rate_kopecks,s.rate_minor)::numeric * COALESCE(p.weekly_minutes,s.weekly_minutes) * 4)
                          FILTER(WHERE s.status='active') / 60),0)::bigint AS plan
 FROM crm_students s LEFT JOIN journal_student_profiles p ON p.teacher_id=s.teacher_id AND p.student_id=s.platform_student_id
 WHERE s.teacher_id=$1
), balances AS (
 SELECT student_id, sum(CASE WHEN kind='payment' THEN amount_minor ELSE -amount_minor END)::bigint AS balance
 FROM crm_entries WHERE teacher_id=$1 AND student_id IS NOT NULL AND voided_at IS NULL
 AND (kind='payment' OR lesson_status='held') AND occurred_on <= $3::text::date
 GROUP BY student_id
), totals AS (
 SELECT COALESCE(-sum(balance) FILTER(WHERE balance < 0),0)::bigint AS debt,
        COALESCE(sum(balance) FILTER(WHERE balance > 0),0)::bigint AS advance
 FROM balances
), activity AS (
 SELECT COALESCE(jsonb_agg(jsonb_build_object(
   'id',s.id,'name',s.name,'subject',s.subject,'billing',s.billing,'paid',COALESCE(a.paid,0),'charged',COALESCE(a.charged,0),
   'minutes',COALESCE(a.minutes,0),'held',COALESCE(a.held,0),'balance',COALESCE(b.balance,0),
   'rate_minor',COALESCE(p.rate_kopecks,s.rate_minor),'lesson_minutes',s.lesson_minutes,
   'advance_minutes',GREATEST(COALESCE(b.balance,0),0)*60/NULLIF(COALESCE(p.rate_kopecks,s.rate_minor),0),
   'last_paid',COALESCE(a.last_paid::text,''),'planned_minor',COALESCE(a.planned_minor,0),
   'next_planned',COALESCE(a.next_planned::text,'')) ORDER BY s.id),'[]'::jsonb) AS rows
 FROM crm_students s
 LEFT JOIN journal_student_profiles p ON p.teacher_id=s.teacher_id AND p.student_id=s.platform_student_id
 LEFT JOIN balances b ON b.student_id=s.id
 LEFT JOIN (
   SELECT student_id, sum(amount_minor) FILTER(WHERE kind='payment') AS paid,
          max(occurred_on) FILTER(WHERE kind='payment') AS last_paid,
          count(*) FILTER(WHERE lesson_status='held') AS held,
          sum(amount_minor) FILTER(WHERE lesson_status='held') AS charged,
          sum(duration_minutes) FILTER(WHERE lesson_status='held') AS minutes,
          sum(amount_minor) FILTER(WHERE lesson_status='planned' AND occurred_on>=date_trunc('week',now() AT TIME ZONE 'Europe/Moscow')::date+7
                                                              AND occurred_on<date_trunc('week',now() AT TIME ZONE 'Europe/Moscow')::date+14) AS planned_minor,
          min(occurred_on) FILTER(WHERE lesson_status='planned' AND occurred_on>=date_trunc('week',now() AT TIME ZONE 'Europe/Moscow')::date+7
                                                              AND occurred_on<date_trunc('week',now() AT TIME ZONE 'Europe/Moscow')::date+14) AS next_planned
   FROM records WHERE student_id IS NOT NULL GROUP BY student_id
 ) a ON a.student_id=s.id
 WHERE s.teacher_id=$1
), expense_categories AS (
 SELECT COALESCE(jsonb_agg(jsonb_build_object('name',category,'amount',amount,'count',entries)
                           ORDER BY amount DESC,category),'[]'::jsonb) AS rows
 FROM (SELECT category,sum(amount_minor) AS amount,count(*) AS entries FROM records WHERE kind='expense' GROUP BY category) c
), buckets AS (
 SELECT 'weekly' AS grouping, day::date AS lo, LEAST(day::date+6,$3::text::date) AS hi
 FROM generate_series($2::text::date::timestamp,$3::text::date::timestamp,interval '7 days') weeks(day)
 UNION ALL
 SELECT 'monthly',GREATEST(day::date,$2::text::date),LEAST((day+interval '1 month - 1 day')::date,$3::text::date)
 FROM generate_series(date_trunc('month',$2::text::date::timestamp),$3::text::date::timestamp,interval '1 month') months(day)
), chart AS (
 SELECT grouping, jsonb_agg(jsonb_build_object('from',lo,'to',hi,'income',data.income,'expense',data.expense,
    'held',data.held,'charged',data.charged,'planned',data.planned,'planned_minor',data.planned_minor,
    'categories',category_data.amounts) ORDER BY lo) AS series
 FROM buckets
 CROSS JOIN LATERAL (
    SELECT COALESCE(sum(amount_minor) FILTER (WHERE kind='payment'),0)::bigint AS income,
           COALESCE(sum(amount_minor) FILTER (WHERE kind='expense'),0)::bigint AS expense,
           count(*) FILTER (WHERE lesson_status='held') AS held,
           count(*) FILTER (WHERE lesson_status='planned') AS planned,
           COALESCE(sum(amount_minor) FILTER (WHERE lesson_status='held'),0)::bigint AS charged,
           COALESCE(sum(amount_minor) FILTER (WHERE lesson_status='planned'),0)::bigint AS planned_minor
    FROM records WHERE occurred_on BETWEEN lo AND hi
 ) data
 CROSS JOIN LATERAL (
    SELECT COALESCE(jsonb_object_agg(category,amount),'{}'::jsonb) AS amounts FROM (
      SELECT category,sum(amount_minor) AS amount FROM records WHERE kind='expense' AND occurred_on BETWEEN lo AND hi GROUP BY category
    ) sums
 ) category_data
 GROUP BY grouping
)
SELECT income,expense,income-expense,charged,held,planned,lessons,active,weekly,plan,
       round((income-expense)::numeric * 60 / NULLIF(held,0))::bigint,
       debt,advance,COALESCE(cfg.monthly_goal_minor,0),COALESCE(cfg.weekly_goal_minutes,0),cfg.expense_budget_minor,
       (SELECT series FROM chart WHERE grouping='weekly'),(SELECT series FROM chart WHERE grouping='monthly'),
       planned_lessons,canceled_lessons,planned_minor,payments,average_payment,recurring,one_time,paused,new,total,activity.rows,expense_categories.rows
FROM ledger CROSS JOIN students CROSS JOIN totals CROSS JOIN activity CROSS JOIN expense_categories
LEFT JOIN crm_settings cfg ON cfg.teacher_id=$1`,
		teacher, period.From, period.To).Scan(&result.IncomeMinor, &result.ExpenseMinor, &result.NetMinor,
		&result.ChargedMinor, &result.HeldMinutes, &result.PlannedMinutes, &result.HeldLessons, &result.ActiveStudents,
		&result.WeeklyMinutes, &result.MonthlyPlanMinor, &result.EffectiveRateMinor, &result.DebtMinor, &result.AdvanceMinor,
		&result.MonthlyGoalMinor, &result.WeeklyGoalMinutes, &result.ExpenseBudgetMinor, &result.Weeks, &result.Months,
		&result.PlannedLessons, &result.CanceledLessons, &result.PlannedMinor, &result.PaymentCount, &result.AveragePaymentMinor,
		&result.RecurringExpenseMinor, &result.OneTimeExpenseMinor, &result.PausedStudents, &result.NewStudents,
		&result.TotalStudents, &result.StudentActivity, &result.ExpenseCategories)
	return result, storageError(err)
}

// ExpenseCategoryNames is loaded only for the operation editor. Suggestions
// span the teacher's active expense records, independent of the report period.
func (s Store) ExpenseCategoryNames(ctx context.Context, teacher int64) ([]string, error) {
	rows, err := s.DB.Pool.Query(ctx, `SELECT DISTINCT category FROM crm_entries
WHERE teacher_id=$1 AND kind='expense' AND voided_at IS NULL AND category<>'' ORDER BY category`, teacher)
	if err != nil {
		return nil, storageError(err)
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	return names, storageError(err)
}
