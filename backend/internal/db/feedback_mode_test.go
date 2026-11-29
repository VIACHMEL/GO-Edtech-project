package db

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestAssignmentFeedbackModes(t *testing.T) {
	f := newBlock1Fixture(t)
	teacher := f.newUser("teacher", "feedback-teacher")
	otherTeacher := f.newUser("teacher", "other-teacher")
	student := f.newUser("student", "feedback-student")
	peer := f.newUser("student", "other-student")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var tasks []int64
	t.Cleanup(func() {
		for _, query := range []string{
			"DELETE FROM attempt_answers WHERE attempt_id IN (SELECT id FROM attempts WHERE assignment_id IN (SELECT id FROM assignments WHERE assigned_by=$1))",
			"DELETE FROM attempts WHERE assignment_id IN (SELECT id FROM assignments WHERE assigned_by=$1)",
			"DELETE FROM assignments WHERE assigned_by=$1",
			"DELETE FROM worksheets WHERE teacher_id=$1",
		} {
			if _, err := f.pool.Exec(context.Background(), query, teacher.ID); err != nil {
				t.Error(err)
			}
		}
		if _, err := f.pool.Exec(context.Background(), "DELETE FROM tasks WHERE id=ANY($1::bigint[])", tasks); err != nil {
			t.Error(err)
		}
	})

	group, err := f.db.CreateGroup(f.ctx, NewGroup{TeacherID: teacher.ID, Name: "Feedback group"})
	must(err)
	for _, member := range []*User{student, peer} {
		must(f.db.LinkTeacherStudent(f.ctx, teacher.ID, member.ID))
		must(f.db.AddGroupMember(f.ctx, group.ID, member.ID))
	}
	must(f.db.LinkTeacherStudent(f.ctx, otherTeacher.ID, student.ID))
	var items []DraftItem
	for i, typ := range []string{"short_answer", "short_answer", "extended_answer"} {
		task, err := f.db.AddTask(f.ctx, &Task{
			SourceURL:  fmt.Sprintf("https://example.test/feedback/%d/%d", f.stamp, i),
			SourceSite: "test", Subject: "math", TaskNumber: i + 1, ExamType: "oge",
			TaskType: typ, ContentText: "Example", Answer: "expected-key",
		})
		must(err)
		tasks = append(tasks, task.TaskID)
		items = append(items, DraftItem{TaskVersionID: task.VersionID, MaxScore: "1.00"})
	}
	revision := int64(0)
	ws, err := f.db.SaveWorksheetDraft(f.ctx, teacher.ID, 0, SaveDraftInput{
		Title: "Feedback", Subject: "math", MaxAttempts: 2, Items: items, ExpectedRevision: &revision, Publish: true,
	})
	must(err)
	groupKey := fmt.Sprintf("c4e88116-0f36-49b3-bd14-%012x", f.stamp&0xffffffffffff)
	assignments, err := f.db.AssignWorksheetToGroup(f.ctx, teacher.ID, ws.ID, group.ID, groupKey, nil, FeedbackImmediate)
	must(err)
	if len(assignments) != 2 || assignments[0].FeedbackMode != FeedbackImmediate || assignments[1].FeedbackMode != FeedbackImmediate {
		t.Fatalf("group mode: %+v", assignments)
	}
	again, err := f.db.AssignWorksheetToGroup(f.ctx, teacher.ID, ws.ID, group.ID, groupKey, nil, FeedbackImmediate)
	must(err)
	if len(again) != 2 || again[0].ID != assignments[0].ID || again[1].ID != assignments[1].ID {
		t.Fatalf("repeated group distribution: %+v", again)
	}
	_, err = f.db.AssignWorksheetToGroup(f.ctx, teacher.ID, ws.ID, group.ID, groupKey, nil)
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("reused distribution changed feedback mode: %v", err)
	}
	manualKey := fmt.Sprintf("adc9b24f-1801-4d96-8ff0-%012x", f.stamp&0xffffffffffff)
	if _, err := f.db.AssignWorksheet(f.ctx, teacher.ID, ws.ID, student.ID, manualKey, nil, "bogus"); !errors.Is(err, ErrValidation) {
		t.Fatalf("invalid mode: %v", err)
	}
	manual, err := f.db.AssignWorksheet(f.ctx, teacher.ID, ws.ID, student.ID, manualKey, nil)
	must(err)
	if manual.FeedbackMode != FeedbackTeacherReview {
		t.Fatalf("old client should retain teacher review, got %s", manual.FeedbackMode)
	}
	immediate := assignments[0]
	if immediate.StudentID != student.ID {
		immediate = assignments[1]
	}
	for _, assignment := range []*Assignment{immediate, manual} {
		attempt, err := f.db.StartOrResumeAttempt(f.ctx, student.ID, assignment.ID)
		must(err)
		answers, err := f.db.GetAttemptAnswers(f.ctx, student.ID, attempt.ID)
		must(err)
		for i, answer := range answers {
			input := AnswerInput{WorksheetItemID: answer.WorksheetItemID, Text: "my-answer"}
			if i == 1 {
				input.Data = map[string]any{"photos": []string{"test-photo.png"}}
			}
			_, err := f.db.SaveAnswer(f.ctx, student.ID, attempt.ID, input)
			must(err)
		}
		must(f.db.AutoGradeAnswer(f.ctx, teacher.ID, attempt.ID, answers[0].WorksheetItemID, 1))
		draft, err := f.db.GetAttemptAnswers(f.ctx, student.ID, attempt.ID)
		must(err)
		if draft[0].Result != nil {
			t.Fatal("autograded draft exposed a result")
		}
		submitted, err := f.db.SubmitAttempt(f.ctx, student.ID, attempt.ID)
		must(err)
		repeated, err := f.db.SubmitAttempt(f.ctx, student.ID, attempt.ID)
		must(err)
		if !submitted.SubmittedAt.Equal(*repeated.SubmittedAt) || submitted.ResultPublishedAt != nil {
			t.Fatal("submission changed on retry or published automatically")
		}
		got, err := f.db.GetAttemptAnswers(f.ctx, student.ID, attempt.ID)
		must(err)
		if assignment.FeedbackMode == FeedbackImmediate {
			if got[0].Result == nil || got[0].Result.IsCorrect || got[0].Result.Comment != "" {
				t.Fatalf("expected immediate short-answer error, got %+v", got[0].Result)
			}
		} else if got[0].Result != nil {
			t.Fatal("teacher-review assignment exposed a short-answer result")
		}
		if got[1].Result != nil || got[2].Result != nil {
			t.Fatal("photo or extended answer exposed a result before publication")
		}
		wire, err := json.Marshal(got)
		must(err)
		if strings.Contains(string(wire), "expected-key") {
			t.Fatal("student response exposed the reference answer")
		}
		teacherAnswers, err := f.db.GetTeacherLiveState(f.ctx, teacher.ID, attempt.ID)
		must(err)
		if teacherAnswers[0].ExpectedAnswer != "expected-key" || !teacherAnswers[0].CanAutoGrade || teacherAnswers[2].CanAutoGrade {
			t.Fatal("teacher answer or auto-grade availability is incorrect")
		}
		if _, err := f.db.GetTeacherLiveState(f.ctx, otherTeacher.ID, attempt.ID); !errors.Is(err, ErrNotFound) {
			t.Fatalf("foreign teacher could access attempt: %v", err)
		}
		if _, err := f.db.GetAttemptAnswers(f.ctx, peer.ID, attempt.ID); !errors.Is(err, ErrNotFound) {
			t.Fatalf("foreign student could access attempt: %v", err)
		}
		must(f.db.ReviewAnswer(f.ctx, teacher.ID, attempt.ID, got[2].WorksheetItemID, 1, "1", "Reviewed"))
		must(f.db.PublishAttemptResult(f.ctx, teacher.ID, attempt.ID))
		final, err := f.db.GetAttemptAnswers(f.ctx, student.ID, attempt.ID)
		must(err)
		if final[0].Result == nil || final[1].Result == nil || final[2].Result == nil || final[2].Result.Comment != "Reviewed" {
			t.Fatal("completed review did not publish all results")
		}
	}
}
