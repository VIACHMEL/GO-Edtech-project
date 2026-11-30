package db

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

func TestHomeworkPaginatesWholeDistributionsAndFiltersBeforePaging(t *testing.T) {
	f := newBlock1Fixture(t)
	teacher := f.newUser("teacher", "homework-teacher")
	other := f.newUser("teacher", "homework-other-teacher")
	student := f.newUser("student", "homework-student")
	group, err := f.db.CreateGroup(f.ctx, NewGroup{TeacherID: teacher.ID, Name: "Homework group"})
	if err != nil {
		t.Fatal(err)
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	task, err := f.db.AddTask(f.ctx, &Task{
		SourceURL: fmt.Sprintf("https://example.test/homework/%d", f.stamp), SourceSite: "test",
		Subject: "math", TaskNumber: 1, ExamType: "oge", TaskType: "short_answer", ContentText: "Example", Answer: "42",
	})
	must(err)
	t.Cleanup(func() {
		for _, query := range []string{
			"DELETE FROM attempt_answers WHERE worksheet_id IN (SELECT id FROM worksheets WHERE teacher_id=$1)",
			"DELETE FROM attempts WHERE worksheet_id IN (SELECT id FROM worksheets WHERE teacher_id=$1)",
			"DELETE FROM assignments WHERE assigned_by=$1",
			"DELETE FROM worksheets WHERE teacher_id=$1",
		} {
			if _, err := f.pool.Exec(context.Background(), query, teacher.ID); err != nil {
				t.Error(err)
			}
		}
		if _, err := f.pool.Exec(context.Background(), "DELETE FROM tasks WHERE id=$1", task.TaskID); err != nil {
			t.Error(err)
		}
	})
	members := []*User{student}
	for i := 1; i < 23; i++ {
		members = append(members, f.newUser("student", fmt.Sprintf("homework-member-%d", i)))
	}
	for _, member := range members {
		must(f.db.LinkTeacherStudent(f.ctx, teacher.ID, member.ID))
		must(f.db.AddGroupMember(f.ctx, group.ID, member.ID))
	}
	must(f.db.LinkTeacherStudent(f.ctx, other.ID, student.ID))
	revision := int64(0)
	ws, err := f.db.SaveWorksheetDraft(f.ctx, teacher.ID, 0, SaveDraftInput{
		Title: "Homework", Subject: "math", MaxAttempts: 2, ExpectedRevision: &revision, Publish: true,
		Items: []DraftItem{{TaskVersionID: task.VersionID, MaxScore: "1.00"}},
	})
	must(err)
	individualKey := fmt.Sprintf("66fa8db4-dba9-436d-bec4-%012x", f.stamp&0xffffffffffff)
	previous, err := f.db.AssignWorksheet(f.ctx, teacher.ID, ws.ID, student.ID, individualKey, nil)
	must(err)
	must(f.db.SetAssignmentStatus(f.ctx, teacher.ID, previous.ID, "cancelled"))
	groupKey := fmt.Sprintf("66fa8db4-dba9-436d-bec5-%012x", f.stamp&0xffffffffffff)
	assignments, err := f.db.AssignWorksheetToGroup(f.ctx, teacher.ID, ws.ID, group.ID, groupKey, nil)
	must(err)
	var groupAssignmentID, firstAttemptID int64
	for _, assignment := range assignments {
		if assignment.StudentID != student.ID {
			continue
		}
		attempt, err := f.db.StartOrResumeAttempt(f.ctx, student.ID, assignment.ID)
		must(err)
		groupAssignmentID, firstAttemptID = assignment.ID, attempt.ID
		answers, err := f.db.GetAttemptAnswers(f.ctx, student.ID, attempt.ID)
		must(err)
		_, err = f.db.SaveAnswer(f.ctx, student.ID, attempt.ID, AnswerInput{WorksheetItemID: answers[0].WorksheetItemID, Text: "42"})
		must(err)
	}
	page, err := f.db.ListTeacherHomework(f.ctx, teacher.ID, student.ID, 0, 1, false)
	must(err)
	if page.Total != 2 || page.NextBeforeID == nil || len(page.Rows) != 23 {
		t.Fatalf("group must remain intact before pagination: %+v", page)
	}
	for _, row := range page.Rows {
		if row.Distribution != groupKey || (row.StudentID != student.ID && row.Progress != nil) {
			t.Fatalf("unexpected row: %+v", row)
		}
		if row.StudentID == student.ID && (row.AttemptStatus != "draft" || row.Progress == nil || *row.Progress != (HomeworkProgress{Saved: 1, Total: 1})) {
			t.Fatalf("incorrect saved progress: %+v", row)
		}
	}
	older, err := f.db.ListTeacherHomework(f.ctx, teacher.ID, student.ID, *page.NextBeforeID, 1, false)
	must(err)
	if older.Total != 2 || older.NextBeforeID != nil || len(older.Rows) != 1 || older.Rows[0].ID != previous.ID {
		t.Fatalf("incorrect older page: %+v", older)
	}
	active, err := f.db.ListTeacherHomework(f.ctx, teacher.ID, student.ID, 0, 1, true)
	must(err)
	if active.Total != 1 || active.NextBeforeID != nil || len(active.Rows) != 1 || active.Rows[0].Status != "active" {
		t.Fatalf("active filter was not applied before pagination: %+v", active)
	}
	_, err = f.db.SubmitAttempt(f.ctx, student.ID, firstAttemptID)
	must(err)
	_, err = f.db.ReopenAttempt(f.ctx, teacher.ID, groupAssignmentID)
	must(err)
	active, err = f.db.ListTeacherHomework(f.ctx, teacher.ID, student.ID, 0, 1, true)
	must(err)
	if len(active.Rows) != 1 || active.Rows[0].Progress == nil || *active.Rows[0].Progress != (HomeworkProgress{Saved: 0, Total: 1}) {
		t.Fatalf("progress must come from the most recent attempt: %+v", active)
	}
	private, err := f.db.ListTeacherHomework(f.ctx, other.ID, student.ID, 0, 1, false)
	must(err)
	if private.Total != 0 || len(private.Rows) != 0 {
		t.Fatalf("another teacher can see the delivery: %+v", private)
	}
	if _, err := f.db.ListTeacherHomework(f.ctx, other.ID, members[1].ID, 0, 1, false); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unrelated student filter: %v", err)
	}
	must(f.db.UnlinkTeacherStudent(f.ctx, teacher.ID, page.Rows[0].StudentID))
	afterUnlink, err := f.db.ListTeacherHomework(f.ctx, teacher.ID, 0, *page.NextBeforeID, 1, false)
	must(err)
	if len(afterUnlink.Rows) != 1 || afterUnlink.Rows[0].ID != previous.ID {
		t.Fatalf("unlinked recipient moved an already displayed distribution behind the cursor: %+v", afterUnlink)
	}
}
