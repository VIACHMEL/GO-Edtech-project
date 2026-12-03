package db

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestIndividualLessonRoomSQL(t *testing.T) {
	f := newBlock1Fixture(t)
	teacher := f.newUser("teacher", "lesson-teacher")
	student := f.newUser("student", "lesson-student")
	outsider := f.newUser("student", "other-student")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(f.db.LinkTeacherStudent(f.ctx, teacher.ID, student.ID))
	must(f.db.LinkTeacherStudent(f.ctx, teacher.ID, outsider.ID))
	task, err := f.db.AddTask(f.ctx, &Task{
		SourceURL: fmt.Sprintf("https://example.test/lesson/%d", f.stamp), SourceSite: "test",
		Subject: "informatics", TaskNumber: 2, ExamType: "ege", TaskType: "short_answer", ContentText: "Example", Answer: "42",
	})
	must(err)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		for _, query := range []string{
			"DELETE FROM boards WHERE id IN (SELECT b.board_id FROM board_links b JOIN worksheets w ON w.id=b.worksheet_id WHERE w.teacher_id=$1)",
			"DELETE FROM attempt_answers WHERE worksheet_id IN (SELECT id FROM worksheets WHERE teacher_id=$1)",
			"DELETE FROM attempts WHERE worksheet_id IN (SELECT id FROM worksheets WHERE teacher_id=$1)",
			"DELETE FROM assignments WHERE assigned_by=$1",
			"DELETE FROM worksheets WHERE teacher_id=$1",
			"DELETE FROM lessons WHERE teacher_id=$1",
		} {
			if _, err := f.pool.Exec(ctx, query, teacher.ID); err != nil {
				t.Error(err)
			}
		}
		if _, err := f.pool.Exec(ctx, "DELETE FROM tasks WHERE id=$1", task.TaskID); err != nil {
			t.Error(err)
		}
	})
	revision := int64(0)
	worksheet, err := f.db.SaveWorksheetDraft(f.ctx, teacher.ID, 0, SaveDraftInput{
		Title: "Lesson practice", Subject: "informatics", MaxAttempts: 1, ExpectedRevision: &revision, Publish: true,
		Items: []DraftItem{{TaskVersionID: task.VersionID, MaxScore: "1.00"}},
	})
	must(err)
	start := time.Now().UTC().Truncate(time.Minute)
	lesson, err := f.db.CreateLesson(f.ctx, teacher.ID, LessonInput{
		Title: "Individual lesson", StudentID: &student.ID, StartAt: start, EndAt: start.Add(time.Hour),
	})
	must(err)
	waiting, err := f.db.GetLessonRoom(f.ctx, student.ID, lesson.ID, "student")
	must(err)
	if waiting.StartedAt != nil || len(waiting.Activities) != 0 {
		t.Fatalf("lesson already started: %+v", waiting)
	}
	if _, err := f.db.GetLessonRoom(f.ctx, outsider.ID, lesson.ID, "student"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unassigned learner can open lesson: %v", err)
	}
	variant := LessonActivityInput{WorksheetID: worksheet.ID}
	if _, err := f.db.AddLessonActivity(f.ctx, teacher.ID, lesson.ID, variant); !errors.Is(err, ErrConflict) {
		t.Fatalf("attachment before start: %v", err)
	}
	must(f.db.StartLesson(f.ctx, teacher.ID, lesson.ID))
	must(f.db.StartLesson(f.ctx, teacher.ID, lesson.ID))
	first, err := f.db.AddLessonActivity(f.ctx, teacher.ID, lesson.ID, variant)
	must(err)
	second, err := f.db.AddLessonActivity(f.ctx, teacher.ID, lesson.ID, LessonActivityInput{TaskID: task.TaskID})
	must(err)
	repeat, err := f.db.AddLessonActivity(f.ctx, teacher.ID, lesson.ID, LessonActivityInput{TaskID: task.TaskID})
	must(err)
	active, err := f.db.GetLessonRoom(f.ctx, student.ID, lesson.ID, "student")
	must(err)
	if active.StartedAt == nil || len(active.Activities) != 2 || repeat.AttemptID != second.AttemptID {
		t.Fatalf("incorrect active lesson: %+v, repeated: %+v", active, repeat)
	}
	for _, activity := range []LessonActivity{first, second} {
		studentSolve, err := f.db.GetSolveAttempt(f.ctx, student.ID, activity.AttemptID)
		must(err)
		teacherSolve, err := f.db.GetSolveAttempt(f.ctx, teacher.ID, activity.AttemptID)
		must(err)
		if !studentSolve.CanAnswer || !teacherSolve.IsTeacher || len(studentSolve.Tasks) != 1 || len(teacherSolve.Tasks) != 1 {
			t.Fatalf("incorrect lesson roles or tasks: %+v / %+v", teacherSolve, studentSolve)
		}
		board := studentSolve.Tasks[0].BoardID
		if board == 0 || teacherSolve.Tasks[0].BoardID != board || studentSolve.LessonID == nil || *studentSolve.LessonID != lesson.ID {
			t.Fatalf("attempt does not share the lesson board: %+v / %+v", teacherSolve, studentSolve)
		}
		if _, err := f.db.GetBoard(f.ctx, outsider.ID, board); !errors.Is(err, ErrNotFound) {
			t.Fatalf("unassigned learner can open the board: %v", err)
		}
		if _, err := f.db.SubmitAttempt(f.ctx, student.ID, activity.AttemptID); !errors.Is(err, ErrAttemptLocked) {
			t.Fatalf("lesson work can be submitted as homework: %v", err)
		}
	}
	studentWork, err := f.db.ListStudentAssignments(f.ctx, student.ID, 0, 10)
	must(err)
	teacherWork, err := f.db.ListTeacherHomework(f.ctx, teacher.ID, student.ID, 0, 10, false)
	must(err)
	variants, err := f.db.ListWorksheets(f.ctx, teacher.ID, 0, 10)
	must(err)
	if len(studentWork) != 0 || teacherWork.Total != 0 || len(variants) != 1 || variants[0].ID != worksheet.ID {
		t.Fatalf("lesson activities appeared in regular work: %+v / %+v / %+v", studentWork, teacherWork, variants)
	}
	must(f.db.UnlinkTeacherStudent(f.ctx, teacher.ID, student.ID))
	if _, err := f.db.GetSolveAttempt(f.ctx, student.ID, second.AttemptID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unlinked learner can still open lesson activity: %v", err)
	}
}
