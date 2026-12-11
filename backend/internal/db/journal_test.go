package db

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestJournalScopeAndMaterialSharing(t *testing.T) {
	f := newBlock1Fixture(t)
	teacher, student, other := f.newUser("teacher", "journal"), f.newUser("student", "participant"), f.newUser("student", "outsider")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(f.db.LinkTeacherStudent(f.ctx, teacher.ID, student.ID))
	must(f.db.LinkTeacherStudent(f.ctx, teacher.ID, other.ID))
	plan := strings.Repeat("Занятие\n", 40)
	must(f.db.UpdateJournalProfile(f.ctx, teacher.ID, student.ID, JournalProfileInput{WeeklyPlan: plan}))
	if err := f.db.UpdateJournalProfile(f.ctx, teacher.ID, student.ID, JournalProfileInput{WeeklyPlan: strings.Repeat("я", 2001), ExpectedRevision: 1}); !errors.Is(err, ErrValidation) {
		t.Fatalf("study plan length: %v", err)
	}
	start := time.Now().UTC().Truncate(time.Minute)
	lesson, err := f.db.CreateLesson(f.ctx, teacher.ID, LessonInput{Title: "Journal lesson", StudentID: &student.ID, StartAt: start, EndAt: start.Add(time.Hour)})
	must(err)
	t.Cleanup(func() {
		_, err := f.pool.Exec(context.Background(), "DELETE FROM lessons WHERE id=$1", lesson.ID)
		must(err)
	})
	must(f.db.UpdateJournalLesson(f.ctx, teacher.ID, student.ID, lesson.ID, JournalLessonInput{Status: "completed", Payment: "paid"}))
	if err := f.db.UpdateJournalLesson(f.ctx, teacher.ID, student.ID, lesson.ID, JournalLessonInput{Status: "completed", Payment: "paid"}); !errors.Is(err, ErrRevisionConflict) {
		t.Fatalf("stale row: %v", err)
	}
	if err := f.db.UpdateJournalLesson(f.ctx, teacher.ID, other.ID, lesson.ID, JournalLessonInput{Status: "completed", Payment: "paid"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("foreign row: %v", err)
	}
	material, err := f.db.AddJournalMaterial(f.ctx, teacher.ID, student.ID, lesson.ID, "material.pdf", []byte("%PDF-1.6 test %%EOF"), false)
	must(err)
	if _, _, err := f.db.ReadJournalMaterial(f.ctx, student.ID, material.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("private file: %v", err)
	}
	must(f.db.ShareJournalMaterial(f.ctx, teacher.ID, student.ID, lesson.ID, material.ID, true))
	_, data, err := f.db.ReadJournalMaterial(f.ctx, student.ID, material.ID)
	must(err)
	if string(data) != "%PDF-1.6 test %%EOF" {
		t.Fatalf("changed original: %q", data)
	}
	if _, _, err := f.db.ReadJournalMaterial(f.ctx, other.ID, material.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("foreign file: %v", err)
	}
	view, err := f.db.GetJournal(f.ctx, student.ID, student.ID, "student", 0, true)
	must(err)
	if len(view.Lessons) != 1 || view.Lessons[0].Payment != "" || len(view.Lessons[0].Materials) != 1 {
		t.Fatalf("student projection: %+v", view)
	}
	paymentPatch := JournalLessonPatch{Payment: "partial", Lessons: []JournalLessonRevision{{ID: lesson.ID, Revision: 1}}}
	must(f.db.PatchJournalLessons(f.ctx, teacher.ID, student.ID, paymentPatch))
	if err := f.db.PatchJournalLessons(f.ctx, teacher.ID, student.ID, paymentPatch); !errors.Is(err, ErrRevisionConflict) {
		t.Fatalf("stale quick edit: %v", err)
	}
	if err := f.db.PatchJournalLessons(f.ctx, teacher.ID, other.ID, paymentPatch); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unrelated participant quick edit: %v", err)
	}
	invalidBatch := JournalLessonPatch{Status: "no_show", Lessons: []JournalLessonRevision{
		{ID: lesson.ID, Revision: 2}, {ID: lesson.ID + 10000000},
	}}
	if err := f.db.PatchJournalLessons(f.ctx, teacher.ID, student.ID, invalidBatch); !errors.Is(err, ErrNotFound) {
		t.Fatalf("batch with missing lesson: %v", err)
	}
	owned, err := f.db.GetJournal(f.ctx, teacher.ID, student.ID, "teacher", 0, false)
	must(err)
	if row := owned.Lessons[0]; row.Payment != "partial" || row.Status != "completed" || row.Revision != 2 {
		t.Fatalf("patch should preserve the other field and roll back invalid batches: %+v", row)
	}
}
