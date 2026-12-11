package main

import (
	"context"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/crm"
	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Only use explicitly configured disposable databases, exactly as the other CRM tests do.
func TestCRMPaymentDefaultsPostgres(t *testing.T) {
	dsn := os.Getenv("EDTECH_TEST_DSN")
	if dsn == "" {
		t.Skip("set EDTECH_TEST_DSN to run PostgreSQL integration tests")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	name := cfg.ConnConfig.Database
	if name != "edtech_test_db" && !strings.HasSuffix(name, "_test") {
		t.Fatalf("refusing non-test database: %q", name)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	store, err := db.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	teacher, other, student := seedCRMActors(t, ctx, store)
	mux := http.NewServeMux()
	registerCRM(mux, store, &sessions{values: map[string]session{
		"teacher": {userID: teacher, expires: time.Now().Add(time.Hour)},
		"other":   {userID: other, expires: time.Now().Add(time.Hour)},
	}})
	card := map[string]any{"platform_student_id": student, "name": "Пакет", "status": "active", "billing": "package",
		"rate_minor": 140000, "weekly_minutes": 180, "lesson_minutes": 90, "package_lessons": 8}
	id := decodeCRMTest[map[string]int64](t, requestCRM(t, mux, "teacher", "POST", "students", card, 201))["id"]
	path := "students/" + strconv.FormatInt(id, 10)
	fetch := func(q string) map[string]any {
		return decodeCRMTest[map[string]any](t, requestCRM(t, mux, "teacher", "GET", path+q, nil, 200))
	}
	patch := func(rev int, want int) {
		card["revision"] = rev
		requestCRM(t, mux, "teacher", "PUT", path, card, want)
	}
	seen := fetch("")
	if seen["lesson_minutes"] != 90.0 || seen["package_lessons"] != 8.0 || seen["last_lesson_minutes"] != nil {
		t.Fatalf("new card: %+v", seen)
	}
	delete(card, "package_lessons")
	delete(card, "lesson_minutes") // old client must not reset preferences
	patch(1, 200)
	seen = fetch("")
	if seen["lesson_minutes"] != 90.0 || seen["package_lessons"] != 8.0 {
		t.Fatal("old client erased terms", seen)
	}
	card["lesson_minutes"] = 1441
	patch(2, 400)
	card["lesson_minutes"] = 90
	card["package_lessons"] = -1
	patch(2, 400)
	delete(card, "package_lessons")
	date := "2026-02-01"
	for i, status := range []string{"held", "held", "held", "planned", "canceled", "no_show", "held"} {
		minutes := 90
		if i >= 3 {
			minutes = 30
		}
		lesson := crm.EntryInput{RequestID: "9217b275-be47-4585-a024-00000000000" + strconv.Itoa(i), Kind: "lesson", StudentID: &id,
			OccurredOn: "2026-02-0" + strconv.Itoa(i+2), DurationMinutes: &minutes, LessonStatus: status}
		e := decodeCRMTest[crm.Entry](t, requestCRM(t, mux, "teacher", "POST", "entries", lesson, 201))
		if i == 6 {
			requestCRM(t, mux, "teacher", "DELETE", "entries/"+strconv.FormatInt(e.ID, 10)+"?revision=1", nil, 200)
		}
	}
	payment := crm.EntryInput{RequestID: "9217b275-be47-4585-a024-000000000009", Kind: "payment", StudentID: &id,
		OccurredOn: date, AmountMinor: crmPtr(int64(1680000)), PaymentMethod: "Перевод"}
	requestCRM(t, mux, "teacher", "POST", "entries", payment, 201)
	seen = fetch("?as_of=2026-02-09")
	if seen["last_lesson_on"] != "2026-02-04" || seen["last_lesson_minutes"] != 90.0 || seen["balance_minor"] != 1050000.0 {
		t.Fatal("incorrect held lesson or ledger total", seen)
	}
	before := fetch("?as_of=2026-02-01")
	if before["last_lesson_on"] != "" || before["last_lesson_minutes"] != nil {
		t.Fatal("future CRM lesson in historical suggestion", before)
	}
	// A completed, linked journal lesson is an optional suggestion, never a financial charge.
	at := time.Date(2026, 2, 5, 20, 0, 0, 0, time.UTC)
	addCalendar := func(start time.Time, state string) {
		l, err := store.CreateLesson(ctx, teacher, db.LessonInput{StudentID: &student, Title: "Урок", StartAt: start, EndAt: start.Add(45 * time.Minute)})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if _, err := store.Pool.Exec(context.Background(), "DELETE FROM lessons WHERE id=$1", l.ID); err != nil {
				t.Error(err)
			}
		})
		if err := store.UpdateJournalLesson(ctx, teacher, student, l.ID, db.JournalLessonInput{Status: state, Payment: "unmarked"}); err != nil {
			t.Fatal(err)
		}
	}
	addCalendar(at, "completed")
	addCalendar(at.AddDate(0, 0, 1), "cancelled")
	addCalendar(at.AddDate(0, 0, 2), "no_show")
	seen = fetch("")
	if seen["last_school_start_at"] == nil || seen["last_school_minutes"] != 45.0 || seen["balance_minor"] != 1050000.0 {
		t.Fatal("school suggestion changed the ledger or was lost", seen)
	}
	when, err := time.Parse(time.RFC3339, seen["last_school_start_at"].(string))
	if err != nil || !when.Equal(at) {
		t.Fatal("wrong school lesson", seen)
	}
	requestCRM(t, mux, "other", "GET", path, nil, 404)
	card["rate_minor"] = 200000
	card["lesson_minutes"] = 0
	card["package_lessons"] = 0
	patch(2, 200)
	seen = fetch("")
	if seen["lesson_minutes"] != nil || seen["package_lessons"] != nil || seen["balance_minor"] != 1050000.0 {
		t.Fatal("changed terms must not reprice existing lessons", seen)
	}
}
