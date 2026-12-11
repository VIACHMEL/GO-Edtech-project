// Package crm implements the private teaching and finance journal.
package crm

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
	"github.com/jackc/pgx/v5/pgtype"
)

const DateLayout = "2006-01-02"
const maxMoney int64 = 10_000_000_000

type Period struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// ParseDate accepts dates as entered in the teacher's journal.
func ParseDate(value string) (time.Time, error) {
	d, err := time.Parse(DateLayout, value)
	if err != nil || d.Year() < 1900 || d.Year() > 9998 {
		return d, invalid("Укажите дату в формате ГГГГ-ММ-ДД")
	}
	return d, nil
}

func (p Period) Validate() error {
	from, err := ParseDate(p.From)
	if err != nil {
		return err
	}
	to, err := ParseDate(p.To)
	if err != nil {
		return err
	}
	if to.Before(from) || to.After(from.AddDate(1, 0, 0)) {
		return invalid("Выберите период до одного года, начиная с более ранней даты")
	}
	return nil
}

type Settings struct {
	MonthlyGoalMinor   int64  `json:"monthly_goal_minor"`
	WeeklyGoalMinutes  int    `json:"weekly_goal_minutes"`
	ExpenseBudgetMinor *int64 `json:"expense_budget_minor"`
}

type Summary struct {
	Period
	Settings
	IncomeMinor           int64             `json:"income_minor"`
	ExpenseMinor          int64             `json:"expense_minor"`
	NetMinor              int64             `json:"net_minor"`
	ChargedMinor          int64             `json:"charged_minor"`
	HeldMinutes           int64             `json:"held_minutes"`
	PlannedMinutes        int64             `json:"planned_minutes"`
	HeldLessons           int64             `json:"held_lessons"`
	ActiveStudents        int64             `json:"active_students"`
	WeeklyMinutes         int64             `json:"weekly_minutes"`
	MonthlyPlanMinor      int64             `json:"monthly_plan_minor"`
	EffectiveRateMinor    *int64            `json:"effective_rate_minor"`
	DebtMinor             int64             `json:"debt_minor"`
	AdvanceMinor          int64             `json:"advance_minor"`
	Weeks                 []WeeklyTotals    `json:"weeks"`
	Months                []WeeklyTotals    `json:"months"`
	PlannedLessons        int64             `json:"planned_lessons"`
	CanceledLessons       int64             `json:"canceled_lessons"`
	PlannedMinor          int64             `json:"planned_minor"`
	PaymentCount          int64             `json:"payment_count"`
	AveragePaymentMinor   int64             `json:"average_payment_minor"`
	RecurringExpenseMinor int64             `json:"recurring_expense_minor"`
	OneTimeExpenseMinor   int64             `json:"one_time_expense_minor"`
	PausedStudents        int64             `json:"paused_students"`
	NewStudents           int64             `json:"new_students"`
	TotalStudents         int64             `json:"total_students"`
	StudentActivity       []StudentActivity `json:"student_activity"`
	ExpenseCategories     []ExpenseCategory `json:"expense_categories"`
	CategorySuggestions   []string          `json:"category_suggestions,omitempty"`
}

type WeeklyTotals struct {
	From         string           `json:"from"`
	To           string           `json:"to"`
	Income       int64            `json:"income"`
	Expense      int64            `json:"expense"`
	Held         int64            `json:"held"`
	Planned      int64            `json:"planned"`
	Charged      int64            `json:"charged"`
	PlannedMinor int64            `json:"planned_minor"`
	Categories   map[string]int64 `json:"categories"`
}

type StudentActivity struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	Subject        string `json:"subject"`
	Billing        string `json:"billing"`
	Paid           int64  `json:"paid"`
	Charged        int64  `json:"charged"`
	Held           int64  `json:"held"`
	Minutes        int64  `json:"minutes"`
	Balance        int64  `json:"balance"`
	AdvanceMinutes *int64 `json:"advance_minutes"`
	RateMinor      int64  `json:"rate_minor"`
	LessonMinutes  *int   `json:"lesson_minutes"`
	LastPaid       string `json:"last_paid"`
	PlannedMinor   int64  `json:"planned_minor"`
	NextPlanned    string `json:"next_planned"`
}

type ExpenseCategory struct {
	Name   string `json:"name"`
	Amount int64  `json:"amount"`
	Count  int64  `json:"count"`
}

type StudentInput struct {
	PlatformStudentID *int64 `json:"platform_student_id"`
	Name              string `json:"name"`
	Subject           string `json:"subject"`
	Telegram          string `json:"telegram"`
	VK                string `json:"vk"`
	Phone             string `json:"phone"`
	ParentContact     string `json:"parent_contact"`
	Note              string `json:"note"`
	Status            string `json:"status"`
	Billing           string `json:"billing"`
	StartedOn         string `json:"started_on"`
	EndedOn           string `json:"ended_on"`
	RateMinor         int64  `json:"rate_minor"`
	WeeklyMinutes     int    `json:"weekly_minutes"`
	// Omitted on update: keep existing preference. Zero: explicitly clear it.
	LessonMinutes  *int `json:"lesson_minutes"`
	PackageLessons *int `json:"package_lessons"`
	Revision       int  `json:"revision"`
}

type Student struct {
	StudentInput
	ID                int64      `json:"id"`
	PaidMinor         int64      `json:"paid_minor"`
	ChargedMinor      int64      `json:"charged_minor"`
	BalanceMinor      int64      `json:"balance_minor"`
	LastPaidOn        string     `json:"last_paid_on"`
	HeldMinutes       int64      `json:"held_minutes"`
	ProfileRate       bool       `json:"profile_rate"`
	ProfileHours      bool       `json:"profile_hours"`
	LastLessonOn      string     `json:"last_lesson_on"`
	LastLessonMinutes *int       `json:"last_lesson_minutes"`
	LastSchoolStartAt *time.Time `json:"last_school_start_at"`
	LastSchoolMinutes *int       `json:"last_school_minutes"`
}

func (s *StudentInput) validate() error {
	for _, field := range []struct {
		value *string
		limit int
	}{
		{&s.Name, 120}, {&s.Subject, 100}, {&s.Telegram, 120}, {&s.VK, 120},
		{&s.Phone, 60}, {&s.ParentContact, 180}, {&s.Note, 2000},
	} {
		if !clean(field.value, field.limit) {
			return invalid("Слишком длинное или некорректное поле карточки")
		}
	}
	if s.Name == "" || !withinMoney(s.RateMinor) || s.WeeklyMinutes < 0 || s.WeeklyMinutes > 10080 || s.PlatformStudentID != nil && *s.PlatformStudentID <= 0 {
		return invalid("Проверьте имя, ставку и недельную нагрузку")
	}
	if (s.LessonMinutes != nil && (*s.LessonMinutes < 0 || *s.LessonMinutes > 1440)) ||
		(s.PackageLessons != nil && (*s.PackageLessons < 0 || *s.PackageLessons > 365)) {
		return invalid("Проверьте длительность занятия и размер пакета")
	}
	switch s.Status {
	case "active", "paused", "completed", "prospect":
	default:
		return invalid("Выберите статус ученика")
	}
	if s.Billing != "hourly" && s.Billing != "package" {
		return invalid("Выберите формат оплаты")
	}
	for _, value := range []string{s.StartedOn, s.EndedOn} {
		if value != "" {
			if _, err := ParseDate(value); err != nil {
				return err
			}
		}
	}
	if s.EndedOn != "" && (s.StartedOn == "" || s.EndedOn < s.StartedOn) {
		return invalid("Окончание должно быть не раньше даты начала")
	}
	return nil
}

type EntryInput struct {
	RequestID       string `json:"request_id"`
	Kind            string `json:"kind"`
	StudentID       *int64 `json:"student_id"`
	OccurredOn      string `json:"occurred_on"`
	AmountMinor     *int64 `json:"amount_minor"`
	DurationMinutes *int   `json:"duration_minutes"`
	LessonStatus    string `json:"lesson_status"`
	Category        string `json:"category"`
	PaymentMethod   string `json:"payment_method"`
	ExpenseType     string `json:"expense_type,omitempty"`
	Purpose         string `json:"purpose,omitempty"`
	Note            string `json:"note"`
	Revision        int    `json:"revision"`
}

type Entry struct {
	ID              int64  `json:"id"`
	Kind            string `json:"kind"`
	StudentID       *int64 `json:"student_id"`
	StudentName     string `json:"student_name"`
	OccurredOn      string `json:"occurred_on"`
	AmountMinor     int64  `json:"amount_minor"`
	DurationMinutes *int   `json:"duration_minutes"`
	LessonStatus    string `json:"lesson_status"`
	LessonRateMinor *int64 `json:"lesson_rate_minor"`
	FixedCharge     bool   `json:"fixed_charge"`
	Category        string `json:"category"`
	PaymentMethod   string `json:"payment_method"`
	ExpenseType     string `json:"expense_type"`
	Purpose         string `json:"purpose"`
	Note            string `json:"note"`
	Revision        int    `json:"revision"`
	Voided          bool   `json:"voided"`
}

func (e *EntryInput) validate(create bool) error {
	if _, err := ParseDate(e.OccurredOn); err != nil {
		return err
	}
	if create {
		var key pgtype.UUID
		if err := key.Scan(e.RequestID); err != nil || !key.Valid || e.Revision != 0 {
			return invalid("Укажите UUID новой записи")
		}
		e.RequestID = key.String()
	} else if e.Revision < 1 || e.RequestID != "" {
		return invalid("Укажите актуальную ревизию записи")
	}
	if !clean(&e.Category, 100) || !clean(&e.PaymentMethod, 100) || !clean(&e.Note, 2000) {
		return invalid("Слишком длинное или некорректное поле записи")
	}
	if !clean(&e.Purpose, 120) || (e.ExpenseType != "" && e.ExpenseType != "recurring" && e.ExpenseType != "one_time") ||
		(e.Kind != "expense" && (e.ExpenseType != "" || e.Purpose != "")) {
		return invalid("Проверьте тип расхода и назначение")
	}
	if (e.StudentID != nil && *e.StudentID <= 0) || (e.AmountMinor != nil && !withinMoney(*e.AmountMinor)) {
		return invalid("Проверьте ученика и сумму")
	}
	if e.Kind == "lesson" {
		if e.StudentID == nil || e.DurationMinutes == nil || *e.DurationMinutes < 1 || *e.DurationMinutes > 1440 ||
			e.Category != "" || e.PaymentMethod != "" {
			return invalid("Укажите ученика и длительность занятия от 1 до 1440 минут")
		}
		switch e.LessonStatus {
		case "planned", "held", "canceled", "no_show":
			return nil
		default:
			return invalid("Выберите статус занятия")
		}
	}
	if e.DurationMinutes != nil || e.LessonStatus != "" || e.AmountMinor == nil || *e.AmountMinor <= 0 {
		return invalid("Укажите положительную сумму")
	}
	switch {
	case e.Kind == "payment" && e.StudentID != nil && e.Category == "", e.Kind == "expense" && e.Category != "":
		return nil
	default:
		return invalid("Для оплаты выберите ученика, для расхода укажите категорию")
	}
}

func withinMoney(value int64) bool { return value >= 0 && value <= maxMoney }

func clean(value *string, limit int) bool {
	*value = strings.TrimSpace(*value)
	return utf8.RuneCountInString(*value) <= limit && !strings.ContainsRune(*value, 0)
}

func invalid(message string) error { return fmt.Errorf("%w: %s", db.ErrValidation, message) }

func lessonCharge(input EntryInput, rate int64) (amount int64, fixed bool, err error) {
	if input.AmountMinor != nil {
		return *input.AmountMinor, true, nil
	}
	amount = (rate*int64(*input.DurationMinutes) + 30) / 60
	if !withinMoney(amount) {
		return 0, false, invalid("Стоимость занятия выходит за допустимые пределы")
	}
	return amount, false, nil
}
