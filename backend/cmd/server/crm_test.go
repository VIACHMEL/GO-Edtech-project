package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/crm"
	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
	"github.com/jackc/pgx/v5/pgxpool"
)

const crmTestPath = "/api/v1/teacher/crm/"

func TestTeacherCRMPostgres(t *testing.T) {
	dsn := os.Getenv("EDTECH_TEST_DSN")
	if dsn == "" {
		t.Skip("set EDTECH_TEST_DSN to run PostgreSQL integration tests")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	if name := cfg.ConnConfig.Database; name != "edtech_test_db" && !strings.HasSuffix(name, "_test") {
		t.Fatalf("refusing to modify non-test database %q", name)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	store, err := db.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	teacher, other, studentUser := seedCRMActors(t, ctx, store)
	mux := http.NewServeMux()
	sessions := &sessions{values: map[string]session{
		"teacher": {userID: teacher, expires: time.Now().Add(time.Hour)},
		"other":   {userID: other, expires: time.Now().Add(time.Hour)},
		"student": {userID: studentUser, expires: time.Now().Add(time.Hour)},
	}}
	registerCRM(mux, store, sessions)

	const period = "?from=2026-02-01&to=2026-02-28"
	const summaryURL = "summary" + period
	requestCRM(t, mux, "", "GET", summaryURL, nil, 401)
	requestCRM(t, mux, "student", "GET", summaryURL, nil, 403)
	requestCRM(t, mux, "teacher", "GET", "summary?from=2026-02-29&to=2026-03-01", nil, 400)
	requestCRM(t, mux, "teacher", "PUT", "settings", map[string]any{"monthly_goal_minor": 300000, "weekly_goal_minutes": 360}, 200)
	requestCRM(t, mux, "teacher", "PUT", "settings", nil, 400)
	requestCRM(t, mux, "teacher", "PUT", "settings", map[string]any{"teacher_id": other}, 400)
	initial := decodeCRMTest[crm.Summary](t, requestCRM(t, mux, "teacher", "GET", summaryURL, nil, 200))
	if initial.MonthlyGoalMinor != 300000 || initial.WeeklyGoalMinutes != 360 || initial.EffectiveRateMinor != nil {
		t.Fatalf("initial summary: %+v", initial)
	}

	card := crm.StudentInput{PlatformStudentID: &studentUser, Name: "Пробный ученик", Status: "active", Billing: "package", RateMinor: 150001, WeeklyMinutes: 120}
	requestCRM(t, mux, "other", "POST", "students", card, 404)
	id := decodeCRMTest[map[string]int64](t, requestCRM(t, mux, "teacher", "POST", "students", card, 201))["id"]
	requestCRM(t, mux, "teacher", "POST", "students", card, 409)
	cardPath := "students/" + strconv.FormatInt(id, 10)
	requestCRM(t, mux, "other", "GET", cardPath, nil, 404)
	requestCRM(t, mux, "student", "GET", cardPath, nil, 403)
	external := crm.StudentInput{Name: "Внешний ученик", Status: "paused", Billing: "hourly"}
	debtor := decodeCRMTest[map[string]int64](t, requestCRM(t, mux, "teacher", "POST", "students", external, 201))["id"]

	lesson := crm.EntryInput{RequestID: "06e050b5-5321-4051-8001-000000000001", Kind: "lesson", StudentID: &id,
		OccurredOn: "2026-02-02", DurationMinutes: crmPtr(90), LessonStatus: "held"}
	held := decodeCRMTest[crm.Entry](t, requestCRM(t, mux, "teacher", "POST", "entries", lesson, 201))
	if held.AmountMinor != 225002 || *held.LessonRateMinor != 150001 {
		t.Fatalf("lesson charge rounding: %+v", held)
	}
	card.RateMinor, card.Revision = 200000, 1
	requestCRM(t, mux, "teacher", "PUT", cardPath, card, 200)
	requestCRM(t, mux, "teacher", "PUT", cardPath, card, 409)

	lesson.RequestID = "06e050b5-5321-4051-8001-000000000002"
	lesson.LessonStatus = "canceled"
	lesson.DurationMinutes = crmPtr(60)
	requestCRM(t, mux, "teacher", "POST", "entries", lesson, 201)
	lesson.RequestID = "06e050b5-5321-4051-8001-000000000003"
	lesson.StudentID, lesson.LessonStatus, lesson.DurationMinutes, lesson.AmountMinor = &debtor, "held", crmPtr(30), crmPtr(int64(50000))
	second := decodeCRMTest[crm.Entry](t, requestCRM(t, mux, "teacher", "POST", "entries", lesson, 201))
	lesson.RequestID = "06e050b5-5321-4051-8001-000000000004"
	lesson.LessonStatus, lesson.DurationMinutes = "planned", crmPtr(45)
	requestCRM(t, mux, "teacher", "POST", "entries", lesson, 201)

	payment := crm.EntryInput{RequestID: "06e050b5-5321-4051-8001-000000000005", Kind: "payment", StudentID: &id,
		OccurredOn: "2026-02-10", AmountMinor: crmPtr(int64(350001)), PaymentMethod: "Перевод"}
	requestCRM(t, mux, "other", "POST", "entries", payment, 404)

	const parallel = 8
	var group sync.WaitGroup
	responses := make(chan *httptest.ResponseRecorder, parallel)
	for range parallel {
		group.Go(func() {
			responses <- serveCRMTest(mux, "teacher", "POST", "entries", payment)
		})
	}
	group.Wait()
	close(responses)
	var paymentID int64
	for response := range responses {
		if response.Code != 201 {
			t.Fatalf("payment retry: %d %s", response.Code, response.Body.String())
		}
		entry := decodeCRMTest[crm.Entry](t, response)
		if paymentID != 0 && entry.ID != paymentID {
			t.Fatal("payment duplicated by retry")
		}
		paymentID = entry.ID
	}

	payment.AmountMinor = crmPtr(int64(9))
	requestCRM(t, mux, "teacher", "POST", "entries", payment, 409)
	payment.RequestID, payment.OccurredOn = "06e050b5-5321-4051-8001-000000000006", "2026-03-01"
	requestCRM(t, mux, "teacher", "POST", "entries", payment, 201)
	expense := crm.EntryInput{RequestID: "06e050b5-5321-4051-8001-000000000007", Kind: "expense",
		OccurredOn: "2026-02-11", AmountMinor: crmPtr(int64(50001)), Category: "Учебные материалы",
		ExpenseType: "recurring", Purpose: "Подготовка к занятиям"}
	recorded := decodeCRMTest[crm.Entry](t, requestCRM(t, mux, "teacher", "POST", "entries", expense, 201))
	if recorded.ExpenseType != expense.ExpenseType || recorded.Purpose != expense.Purpose {
		t.Fatalf("expense details were lost: %+v", recorded)
	}
	requestCRM(t, mux, "teacher", "PUT", "settings", map[string]any{
		"monthly_goal_minor": 300000, "weekly_goal_minutes": 360, "expense_budget_minor": 100000,
	}, 200)
	requestCRM(t, mux, "teacher", "PUT", "settings", map[string]any{
		"monthly_goal_minor": 300000, "weekly_goal_minutes": 360,
	}, 200)
	namesURL := "summary?from=2025-01-01&to=2025-01-31&include=expense_categories"
	names := decodeCRMTest[crm.Summary](t, requestCRM(t, mux, "teacher", "GET", namesURL, nil, 200))
	otherNames := decodeCRMTest[crm.Summary](t, requestCRM(t, mux, "other", "GET", namesURL, nil, 200))
	if len(names.CategorySuggestions) != 1 || names.CategorySuggestions[0] != expense.Category || len(otherNames.CategorySuggestions) != 0 {
		t.Fatalf("unscoped or missing expense suggestions: teacher=%v other=%v", names.CategorySuggestions, otherNames.CategorySuggestions)
	}
	negative := expense
	negative.AmountMinor = crmPtr(int64(-1))
	requestCRM(t, mux, "teacher", "POST", "entries", negative, 400)

	entryPath := "entries/" + strconv.FormatInt(held.ID, 10)
	requestCRM(t, mux, "other", "GET", entryPath, nil, 404)
	requestCRM(t, mux, "other", "DELETE", entryPath+"?revision=1", nil, 404)
	teacherSummary := decodeCRMTest[crm.Summary](t, requestCRM(t, mux, "teacher", "GET", summaryURL, nil, 200))
	if teacherSummary.IncomeMinor != 350001 || teacherSummary.ExpenseMinor != 50001 || teacherSummary.NetMinor != 300000 ||
		teacherSummary.ChargedMinor != 275002 || teacherSummary.HeldMinutes != 120 || teacherSummary.HeldLessons != 2 ||
		teacherSummary.PlannedMinutes != 45 || teacherSummary.ActiveStudents != 1 || teacherSummary.WeeklyMinutes != 120 ||
		teacherSummary.MonthlyPlanMinor != 1600000 || teacherSummary.EffectiveRateMinor == nil || *teacherSummary.EffectiveRateMinor != 150000 ||
		teacherSummary.AdvanceMinor != 124999 || teacherSummary.DebtMinor != 50000 {
		t.Fatalf("period totals: %+v", teacherSummary)
	}
	if teacherSummary.ExpenseBudgetMinor == nil || *teacherSummary.ExpenseBudgetMinor != 100000 ||
		teacherSummary.RecurringExpenseMinor != 50001 || teacherSummary.OneTimeExpenseMinor != 0 ||
		teacherSummary.PaymentCount != 1 || teacherSummary.AveragePaymentMinor != 350001 ||
		teacherSummary.PlannedLessons != 1 || teacherSummary.CanceledLessons != 1 || len(teacherSummary.Months) != 1 ||
		teacherSummary.Months[0].Categories[expense.Category] != 50001 || len(teacherSummary.StudentActivity) != 2 {
		t.Fatalf("dashboard data differs from the ledger: %+v", teacherSummary)
	}
	categorized := decodeCRMTest[crm.EntriesPage](t, requestCRM(t, mux, "teacher", "GET",
		"entries"+period+"&kind=expense&category="+url.QueryEscape(expense.Category), nil, 200))
	if len(categorized.Entries) != 1 || categorized.Entries[0].ID != recorded.ID {
		t.Fatalf("category filter: %+v", categorized)
	}
	empty := decodeCRMTest[crm.Summary](t, requestCRM(t, mux, "other", "GET", summaryURL, nil, 200))
	if empty.IncomeMinor != 0 || empty.ActiveStudents != 0 || empty.ExpenseMinor != 0 || empty.ExpenseBudgetMinor != nil ||
		len(empty.StudentActivity) != 0 || len(empty.ExpenseCategories) != 0 {
		t.Fatalf("another teacher's report exposed private data: %+v", empty)
	}

	before := decodeCRMTest[crm.Student](t, requestCRM(t, mux, "teacher", "GET", cardPath+"?as_of=2026-02-09", nil, 200))
	after := decodeCRMTest[crm.Student](t, requestCRM(t, mux, "teacher", "GET", cardPath+"?as_of=2026-02-28", nil, 200))
	if before.BalanceMinor != -225002 || after.BalanceMinor != 124999 || after.LastPaidOn != "2026-02-10" {
		t.Fatalf("as-of balance: before %d, after %+v", before.BalanceMinor, after)
	}
	entries := "entries" + period + "&limit=2"
	firstPage := decodeCRMTest[crm.EntriesPage](t, requestCRM(t, mux, "teacher", "GET", entries, nil, 200))
	secondPage := decodeCRMTest[crm.EntriesPage](t, requestCRM(t, mux, "teacher", "GET", entries+"&before="+firstPage.Next, nil, 200))
	if len(firstPage.Entries) != 2 || len(secondPage.Entries) != 2 || firstPage.Entries[1].ID == secondPage.Entries[0].ID {
		t.Fatalf("pagination: first %+v second %+v", firstPage, secondPage)
	}
	cards := decodeCRMTest[crm.StudentsPage](t, requestCRM(t, mux, "teacher", "GET", "students?limit=1&as_of=2026-02-28", nil, 200))
	if len(cards.Students) != 1 || cards.Next != id || cards.Students[0].BalanceMinor != 124999 {
		t.Fatalf("student page: %+v", cards)
	}

	correction := crm.EntryInput{Kind: "lesson", StudentID: &id, OccurredOn: "2026-02-02",
		DurationMinutes: crmPtr(60), LessonStatus: "held", Revision: 1}
	updated := decodeCRMTest[crm.Entry](t, requestCRM(t, mux, "teacher", "PUT", entryPath, correction, 200))
	if updated.AmountMinor != 150001 || updated.Revision != 2 {
		t.Fatalf("duration correction changed historical rate: %+v", updated)
	}
	requestCRM(t, mux, "teacher", "PUT", entryPath, correction, 409)
	voidPath := "entries/" + strconv.FormatInt(second.ID, 10) + "?revision=1"
	requestCRM(t, mux, "teacher", "DELETE", voidPath, nil, 200)
	requestCRM(t, mux, "teacher", "DELETE", voidPath, nil, 200)
	final := decodeCRMTest[crm.Summary](t, requestCRM(t, mux, "teacher", "GET", summaryURL, nil, 200))
	if final.ChargedMinor != 150001 || final.HeldMinutes != 60 || final.AdvanceMinor != 200000 || final.DebtMinor != 0 {
		t.Fatalf("corrected report: %+v", final)
	}
	if len(final.Weeks) != 4 || final.Weeks[0].Held != 1 ||
		final.Weeks[1].Income != final.IncomeMinor || final.Weeks[1].Expense != final.ExpenseMinor {
		t.Fatalf("weekly series must use the same ledger as the report: %+v", final.Weeks)
	}
	if err := store.UpdateJournalProfile(ctx, teacher, studentUser, db.JournalProfileInput{
		WeeklyMinutes: crmPtr(180), RateKopecks: crmPtr(int64(200000)),
	}); err != nil {
		t.Fatal(err)
	}
	linked := decodeCRMTest[crm.Student](t, requestCRM(t, mux, "teacher", "GET", cardPath+"?as_of=2026-02-28", nil, 200))
	if linked.RateMinor != 200000 || linked.WeeklyMinutes != 180 {
		t.Fatalf("linked CRM card must read the terms from the student profile: %+v", linked)
	}
	planned := crm.EntryInput{RequestID: "06e050b5-5321-4051-8001-000000000033", Kind: "lesson", StudentID: &id,
		OccurredOn: "2026-02-05", DurationMinutes: crmPtr(60), LessonStatus: "planned"}
	newLesson := decodeCRMTest[crm.Entry](t, requestCRM(t, mux, "teacher", "POST", "entries", planned, 201))
	if newLesson.AmountMinor != 200000 {
		t.Fatalf("new lessons must use the updated profile rate: %+v", newLesson)
	}
	if _, err := store.Pool.Exec(ctx, "DELETE FROM teacher_students WHERE teacher_id=$1 AND student_id=$2", teacher, studentUser); err != nil {
		t.Fatal(err)
	}
	unlinked := decodeCRMTest[crm.Student](t, requestCRM(t, mux, "teacher", "GET", cardPath+"?as_of=2026-02-28", nil, 200))
	if unlinked.PlatformStudentID != nil || unlinked.BalanceMinor != 200000 {
		t.Fatalf("unlink must preserve private CRM history: %+v", unlinked)
	}
}

func seedCRMActors(t *testing.T, ctx context.Context, store *db.DB) (int64, int64, int64) {
	t.Helper()
	stamp := strconv.FormatInt(time.Now().UnixNano(), 10)
	var ids []int64
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		for _, query := range []string{
			"DELETE FROM crm_entries WHERE teacher_id=ANY($1)",
			"DELETE FROM crm_students WHERE teacher_id=ANY($1)",
			"DELETE FROM crm_settings WHERE teacher_id=ANY($1)",
			"DELETE FROM teacher_students WHERE teacher_id=ANY($1)",
			"DELETE FROM users WHERE id=ANY($1)",
		} {
			if _, err := store.Pool.Exec(cleanup, query, ids); err != nil {
				t.Errorf("cleanup CRM: %v", err)
			}
		}
	})
	for i, role := range []string{"teacher", "teacher", "student"} {
		user, err := store.CreateUser(ctx, db.NewUser{Name: "CRM test", Role: role,
			Email: "crm-" + stamp + "-" + strconv.Itoa(i) + "@example.invalid", PasswordHash: "test-only"})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, user.ID)
	}
	if _, err := store.Pool.Exec(ctx, "INSERT INTO teacher_students(teacher_id,student_id) VALUES($1,$2)", ids[0], ids[2]); err != nil {
		t.Fatal(err)
	}
	return ids[0], ids[1], ids[2]
}

func crmPtr[T any](value T) *T { return &value }

func serveCRMTest(handler http.Handler, token, method, path string, payload any) *httptest.ResponseRecorder {
	raw, _ := json.Marshal(payload)
	request := httptest.NewRequest(method, crmTestPath+path, bytes.NewReader(raw))
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func requestCRM(t *testing.T, handler http.Handler, token, method, path string, payload any, status int) *httptest.ResponseRecorder {
	t.Helper()
	response := serveCRMTest(handler, token, method, path, payload)
	if response.Code != status {
		t.Fatalf("%s %s: expected %d, got %d: %s", method, path, status, response.Code, response.Body.String())
	}
	if response.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("CRM response must not be cached")
	}
	return response
}

func decodeCRMTest[T any](t *testing.T, response *httptest.ResponseRecorder) T {
	t.Helper()
	var value T
	if err := json.Unmarshal(response.Body.Bytes(), &value); err != nil {
		t.Fatal(err)
	}
	return value
}
