package db

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestLessonRecipientsAndRevisionSQL(t *testing.T) {
	f := newBlock1Fixture(t)
	teacher := f.newUser("teacher", "Teacher")
	outsider := f.newUser("teacher", "Outsider")
	student := f.newUser("student", "First")
	second := f.newUser("student", "Second")
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := f.pool.Exec(ctx, "DELETE FROM lessons WHERE teacher_id=$1", teacher.ID); err != nil {
			t.Errorf("lesson cleanup: %v", err)
		}
	})
	for _, user := range []*User{student, second} {
		if err := f.db.LinkTeacherStudent(f.ctx, teacher.ID, user.ID); err != nil {
			t.Fatal(err)
		}
	}
	group, err := f.db.CreateGroup(f.ctx, NewGroup{TeacherID: teacher.ID, Name: "Group"})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.db.AddGroupMember(f.ctx, group.ID, student.ID); err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 11, 29, 21, 0, 0, 0, time.UTC)
	followingWeek := start.AddDate(0, 0, 7)
	input := LessonInput{Title: "  Practice  ", StartAt: start, EndAt: start.Add(time.Hour), GroupID: &group.ID}
	if _, err := f.db.CreateLesson(f.ctx, outsider.ID, input); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another teacher's group: %v", err)
	}
	lesson, err := f.db.CreateLesson(f.ctx, teacher.ID, input)
	if err != nil || lesson.Title != "Practice" || lesson.Revision != 1 {
		t.Fatalf("create: %+v, %v", lesson, err)
	}
	if _, err := f.db.GetTeacherLesson(f.ctx, outsider.ID, lesson.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another teacher's lesson: %v", err)
	}
	if err := f.db.AddGroupMember(f.ctx, group.ID, second.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.db.RemoveGroupMember(f.ctx, group.ID, student.ID); err != nil {
		t.Fatal(err)
	}
	revision := lesson.Revision
	input.ExpectedRevision = &revision
	input.Title = "Rescheduled"
	if _, err := f.db.UpdateLesson(f.ctx, outsider.ID, lesson.ID, input); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another teacher may not edit lesson: %v", err)
	}
	moved, err := f.db.UpdateLesson(f.ctx, teacher.ID, lesson.ID, input)
	if err != nil || moved.ID != lesson.ID || moved.Revision != 2 {
		t.Fatalf("edit: %+v, %v", moved, err)
	}
	input.Title = "Stale"
	if _, err := f.db.UpdateLesson(f.ctx, teacher.ID, lesson.ID, input); !errors.Is(err, ErrRevisionConflict) {
		t.Fatalf("stale revision: %v", err)
	}
	result, err := f.db.ListStudentLessons(f.ctx, student.ID, start, followingWeek)
	if err != nil || len(result) != 1 || result[0].Title != "Rescheduled" || result[0].GroupID != nil {
		t.Fatalf("participant should see edited lesson: %+v, %v", result, err)
	}
	result, err = f.db.ListStudentLessons(f.ctx, second.ID, start, followingWeek)
	if err != nil || len(result) != 0 {
		t.Fatalf("later group member must not see original booking: %+v, %v", result, err)
	}
	revision = moved.Revision
	input.Title, input.StartAt, input.EndAt = "Next week", followingWeek, followingWeek.Add(time.Hour)
	input.GroupID, input.StudentID = nil, &second.ID
	newLesson, err := f.db.UpdateLesson(f.ctx, teacher.ID, lesson.ID, input)
	if err != nil || newLesson.ID != lesson.ID || newLesson.Revision != 3 {
		t.Fatalf("change recipient: %+v, %v", newLesson, err)
	}
	result, err = f.db.ListTeacherLessons(f.ctx, teacher.ID, start, followingWeek)
	if err != nil || len(result) != 0 {
		t.Fatalf("end of interval must be exclusive: %+v, %v", result, err)
	}
	end := followingWeek.AddDate(0, 0, 7)
	result, err = f.db.ListStudentLessons(f.ctx, student.ID, followingWeek, end)
	if err != nil || len(result) != 0 {
		t.Fatalf("previous recipient still sees lesson: %+v, %v", result, err)
	}
	result, err = f.db.ListStudentLessons(f.ctx, second.ID, followingWeek, end)
	if err != nil || len(result) != 1 || result[0].ID != lesson.ID {
		t.Fatalf("new recipient cannot see lesson: %+v, %v", result, err)
	}
}

func TestLessonRecipientRevocationSQL(t *testing.T) {
	f := newBlock1Fixture(t)
	teacher := f.newUser("teacher", "Teacher")
	student := f.newUser("student", "Student")
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := f.pool.Exec(ctx, "DELETE FROM lessons WHERE teacher_id=$1", teacher.ID); err != nil {
			t.Errorf("lesson cleanup: %v", err)
		}
	})
	if err := f.db.LinkTeacherStudent(f.ctx, teacher.ID, student.ID); err != nil {
		t.Fatal(err)
	}
	group, err := f.db.CreateGroup(f.ctx, NewGroup{TeacherID: teacher.ID, Name: "Group"})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.db.AddGroupMember(f.ctx, group.ID, student.ID); err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 11, 30, 18, 0, 0, 0, time.UTC)
	weekEnd := start.AddDate(0, 0, 7)
	individualInput := LessonInput{Title: "Individual", StartAt: start, EndAt: start.Add(time.Hour), StudentID: &student.ID}
	individual, err := f.db.CreateLesson(f.ctx, teacher.ID, individualInput)
	if err != nil {
		t.Fatal(err)
	}
	groupInput := LessonInput{Title: "Group", StartAt: start, EndAt: start.Add(time.Hour), GroupID: &group.ID}
	groupLesson, err := f.db.CreateLesson(f.ctx, teacher.ID, groupInput)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.db.ArchiveGroup(f.ctx, group.ID, teacher.ID); err != nil {
		t.Fatal(err)
	}
	t.Run("archive allows rescheduling existing lesson and keeps its participants", func(t *testing.T) {
		edit := groupInput
		edit.ExpectedRevision = &groupLesson.Revision
		edit.StartAt, edit.EndAt = start.Add(time.Hour), start.Add(2*time.Hour)
		moved, err := f.db.UpdateLesson(f.ctx, teacher.ID, groupLesson.ID, edit)
		if err != nil || moved.ID != groupLesson.ID || !moved.StartAt.Equal(edit.StartAt) {
			t.Fatalf("reschedule archived group: %+v, %v", moved, err)
		}
		result, err := f.db.ListStudentLessons(f.ctx, student.ID, start, weekEnd)
		if err != nil || len(result) != 2 || result[1].ID != groupLesson.ID || !result[1].StartAt.Equal(edit.StartAt) {
			t.Fatalf("active student should see rescheduled group lesson: %+v, %v", result, err)
		}
	})
	t.Run("archived group cannot be chosen for another lesson", func(t *testing.T) {
		edit := groupInput
		edit.ExpectedRevision = &individual.Revision
		if _, err := f.db.UpdateLesson(f.ctx, teacher.ID, individual.ID, edit); !errors.Is(err, ErrNotFound) {
			t.Fatalf("archived group accepted: %v", err)
		}
	})
	if err := f.db.UnlinkTeacherStudent(f.ctx, teacher.ID, student.ID); err != nil {
		t.Fatal(err)
	}
	t.Run("unlink hides both kinds of scheduled lessons", func(t *testing.T) {
		result, err := f.db.ListStudentLessons(f.ctx, student.ID, start, weekEnd)
		if err != nil || len(result) != 0 {
			t.Fatalf("revoked student still sees schedule: %+v, %v", result, err)
		}
	})
	t.Run("unlink allows existing lesson edits without assigning new ones", func(t *testing.T) {
		if _, err := f.db.CreateLesson(f.ctx, teacher.ID, individualInput); !errors.Is(err, ErrNotFound) {
			t.Fatalf("unlinked student accepted for new lesson: %v", err)
		}
		edit := individualInput
		edit.ExpectedRevision = &individual.Revision
		edit.Title = "Moved after unlink"
		edit.StartAt, edit.EndAt = start.Add(2*time.Hour), start.Add(3*time.Hour)
		moved, err := f.db.UpdateLesson(f.ctx, teacher.ID, individual.ID, edit)
		if err != nil || moved.ID != individual.ID || moved.Title != edit.Title || !moved.StartAt.Equal(edit.StartAt) {
			t.Fatalf("reschedule existing student lesson: %+v, %v", moved, err)
		}
	})
}

func TestLessonRejectsInvalidRecipientOrIntervalBeforeWrite(t *testing.T) {
	store := new(DB)
	start := time.Date(2026, 12, 1, 18, 0, 0, 0, time.UTC)
	id := int64(1)
	for _, input := range []LessonInput{
		{Title: "Lesson", StartAt: start, EndAt: start.Add(time.Hour)},
		{Title: "Lesson", StartAt: start, EndAt: start.Add(time.Hour), StudentID: &id, GroupID: &id},
		{Title: "Lesson", StartAt: start, EndAt: start, StudentID: &id},
		{Title: "   ", StartAt: start, EndAt: start.Add(time.Hour), StudentID: &id},
	} {
		if _, err := store.CreateLesson(context.Background(), 1, input); !errors.Is(err, ErrValidation) {
			t.Errorf("invalid lesson: got %v", err)
		}
	}
	input := LessonInput{Title: "Lesson", StartAt: start, EndAt: start.Add(time.Hour), StudentID: &id}
	if _, err := store.UpdateLesson(context.Background(), 1, 1, input); !errors.Is(err, ErrValidation) {
		t.Errorf("update without revision: got %v", err)
	}
}
