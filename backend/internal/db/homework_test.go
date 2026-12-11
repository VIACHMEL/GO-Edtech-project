package db

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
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
	past := time.Now().Add(-time.Hour)
	must(f.db.UpdateAssignmentDeadline(f.ctx, teacher.ID, groupAssignmentID, &past))
	studentActive, err := f.db.ListStudentAssignmentsByTab(f.ctx, student.ID, 0, 10, "active")
	must(err)
	if len(studentActive) != 1 || studentActive[0].ID != groupAssignmentID {
		t.Fatalf("expired editable homework disappeared from active list: %+v", studentActive)
	}
	active, err := f.db.ListTeacherHomework(f.ctx, teacher.ID, student.ID, 0, 1, true)
	must(err)
	if active.Total != 1 || active.NextBeforeID != nil || len(active.Rows) != 1 || active.Rows[0].Status != "active" {
		t.Fatalf("active filter was not applied before pagination: %+v", active)
	}
	submission, err := f.db.SubmitAttempt(f.ctx, student.ID, firstAttemptID)
	must(err)
	if !submission.IsLate {
		t.Fatal("late submission was not marked")
	}
	checkPending := func(want int) {
		t.Helper()
		dashboard, err := f.db.TeacherDashboard(f.ctx, teacher.ID, time.Now())
		must(err)
		queue, err := f.db.TeacherHomeworkPage(f.ctx, teacher.ID, HomeworkFilter{Limit: 1, Tab: "review"})
		must(err)
		if dashboard.Pending != want || dashboard.Pending != queue.Total {
			t.Fatalf("pending=%d, review total=%d, want=%d", dashboard.Pending, queue.Total, want)
		}
	}
	checkPending(1)
	reopened, err := f.db.ReopenAttempt(f.ctx, teacher.ID, groupAssignmentID)
	must(err)
	checkPending(0)
	active, err = f.db.ListTeacherHomework(f.ctx, teacher.ID, student.ID, 0, 1, true)
	must(err)
	if len(active.Rows) != 1 || active.Rows[0].Progress == nil || *active.Rows[0].Progress != (HomeworkProgress{Saved: 0, Total: 1}) {
		t.Fatalf("progress must come from the most recent attempt: %+v", active)
	}
	_, err = f.db.SubmitAttempt(f.ctx, student.ID, reopened.ID)
	must(err)
	checkPending(1)
	must(f.db.PublishAttemptResult(f.ctx, teacher.ID, reopened.ID))
	checkPending(0)
	published, err := f.db.TeacherHomeworkPage(f.ctx, teacher.ID, HomeworkFilter{Tab: "reviewed", Limit: 10, StudentID: student.ID, Sort: "oldest"})
	must(err)
	if len(published.Rows) != 1 || published.Rows[0].PublishedAt == nil || published.Rows[0].MaxScore == nil || *published.Rows[0].MaxScore != 1 || published.Rows[0].Score == nil || *published.Rows[0].Score != 0 {
		t.Fatalf("published score and actual review date: %+v", published.Rows)
	}
	history, err := f.db.ListAssignmentAttempts(f.ctx, teacher.ID, groupAssignmentID)
	must(err)
	if len(history) != 2 || history[1].ResultPublishedBy == nil || *history[1].ResultPublishedBy != teacher.ID {
		t.Fatalf("published attempt missing publisher: %+v", history)
	}
	lessonQueue, err := f.db.TeacherHomeworkPage(f.ctx, teacher.ID, HomeworkFilter{Tab: "lesson", Limit: 10})
	must(err)
	if lessonQueue.Total != 0 {
		t.Fatal("a homework attempt leaked into the lesson queue")
	}
	notFound, err := f.db.TeacherHomeworkPage(f.ctx, teacher.ID, HomeworkFilter{Tab: "deliveries", Limit: 1, Query: "nonexistent title"})
	must(err)
	if notFound.Total != 0 {
		t.Fatalf("unmatched homework visible: %+v", notFound)
	}
	summary, err := f.db.GetResultSummary(f.ctx, teacher.ID, "teacher", ResultSummaryOptions{StudentID: &student.ID, Limit: 10})
	must(err)
	if len(summary.History) != 1 || !summary.History[0].IsLate {
		t.Fatalf("published late submission missing from analytics: %+v", summary.History)
	}

	moscow := time.FixedZone("MSK", 3*60*60)
	today := time.Date(2026, 11, 30, 0, 30, 0, 0, moscow)
	// Both submissions count in activity, even though only the newest attempt
	// determines the review queue. Boundaries are Moscow days, not UTC days.
	for _, dates := range []struct {
		first, second     string
		firstDay, lastDay int
	}{
		{"2026-11-23T21:00:00Z", "2026-11-30T20:59:59Z", 1, 1},
		{"2026-11-23T20:59:59Z", "2026-11-30T21:00:00Z", 0, 0},
	} {
		_, err := f.pool.Exec(f.ctx, "UPDATE attempts SET submitted_at=$2::timestamptz WHERE id=$1", firstAttemptID, dates.first)
		must(err)
		_, err = f.pool.Exec(f.ctx, "UPDATE attempts SET submitted_at=$2::timestamptz WHERE id=$1", reopened.ID, dates.second)
		must(err)
		dashboard, err := f.db.TeacherDashboard(f.ctx, teacher.ID, today)
		must(err)
		if len(dashboard.Activity) != 7 || dashboard.Activity[0] != (DashboardDay{Day: "2026-11-24", Count: dates.firstDay}) ||
			dashboard.Activity[6] != (DashboardDay{Day: "2026-11-30", Count: dates.lastDay}) {
			t.Fatalf("Moscow week boundaries: %+v", dashboard.Activity)
		}
		for _, day := range dashboard.Activity[1:6] {
			if day.Count != 0 {
				t.Fatalf("day without submissions must be zero: %+v", day)
			}
		}
		otherDashboard, err := f.db.TeacherDashboard(f.ctx, other.ID, today)
		must(err)
		if otherDashboard.Pending != 0 {
			t.Fatalf("another teacher can see pending work: %+v", otherDashboard)
		}
		for _, day := range otherDashboard.Activity {
			if day.Count != 0 {
				t.Fatalf("another teacher can see activity: %+v", day)
			}
		}
	}
	private, err := f.db.ListTeacherHomework(f.ctx, other.ID, student.ID, 0, 1, false)
	must(err)
	if private.Total != 0 || len(private.Rows) != 0 {
		t.Fatalf("another teacher can see the delivery: %+v", private)
	}
	if _, err := f.db.ListTeacherHomework(f.ctx, other.ID, members[1].ID, 0, 1, false); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unrelated student filter: %v", err)
	}
	// A distribution may include several pupils. The sort key belongs to the whole
	// distribution so its second member cannot leak onto the next page.
	soon := time.Now().UTC().AddDate(0, 0, 1)
	later := soon.AddDate(0, 0, 8)
	for _, a := range assignments {
		must(f.db.UpdateAssignmentDeadline(f.ctx, teacher.ID, a.ID, &later))
	}
	// The historical individual assignment is cancelled, so set its fixture deadline directly.
	_, err = f.pool.Exec(f.ctx, "UPDATE assignments SET due_at=$1 WHERE id=$2", soon, previous.ID)
	must(err)
	sorted, err := f.db.TeacherHomeworkPage(f.ctx, teacher.ID, HomeworkFilter{Tab: "deliveries", Limit: 1, Sort: "deadline"})
	must(err)
	if len(sorted.Rows) != 1 || sorted.Rows[0].ID != previous.ID || sorted.NextBeforeID == nil {
		t.Fatalf("first deadline page: %+v", sorted)
	}
	following, err := f.db.TeacherHomeworkPage(f.ctx, teacher.ID, HomeworkFilter{Tab: "deliveries", Limit: 1, Sort: "deadline", BeforeID: *sorted.NextBeforeID})
	must(err)
	if len(following.Rows) != len(assignments) || following.NextBeforeID != nil {
		t.Fatalf("split or missing delivery: %+v", following)
	}
	pupil, err := f.db.ListStudentAssignmentsByTab(f.ctx, student.ID, 0, 1, "", "deadline_desc")
	must(err)
	if len(pupil) != 1 || pupil[0].ID != groupAssignmentID {
		t.Fatalf("student later-first page: %+v", pupil)
	}
	pupil, err = f.db.ListStudentAssignmentsByTab(f.ctx, student.ID, pupil[0].ID, 1, "", "deadline_desc")
	must(err)
	if len(pupil) != 1 || pupil[0].ID != previous.ID {
		t.Fatalf("student cursor ignored deadline: %+v", pupil)
	}
	// Clock order must not be inferred from assignment identifiers or the
	// display grouping. The cursor should preserve the global sort.
	var orderedIDs []int64
	for _, row := range assignments {
		if row.StudentID == student.ID {
			continue
		}
		attempt, err := f.db.StartOrResumeAttempt(f.ctx, row.StudentID, row.ID)
		must(err)
		_, err = f.db.SubmitAttempt(f.ctx, row.StudentID, attempt.ID)
		must(err)
		_, err = f.pool.Exec(f.ctx, "UPDATE attempts SET submitted_at=$2 WHERE id=$1", attempt.ID, time.Now().UTC().Add(time.Duration(len(orderedIDs)-2)*time.Hour))
		must(err)
		orderedIDs = append(orderedIDs, row.ID)
		if len(orderedIDs) == 2 {
			break
		}
	}
	oldest, err := f.db.TeacherHomeworkPage(f.ctx, teacher.ID, HomeworkFilter{Tab: "review", Sort: "oldest", Limit: 1})
	must(err)
	if oldest.Total != 2 || len(oldest.Rows) != 1 || oldest.Rows[0].ID != orderedIDs[0] || oldest.NextBeforeID == nil {
		t.Fatalf("oldest pending: %+v", oldest)
	}
	next, err := f.db.TeacherHomeworkPage(f.ctx, teacher.ID, HomeworkFilter{Tab: "review", Sort: "oldest", Limit: 1, BeforeID: *oldest.NextBeforeID})
	must(err)
	if len(next.Rows) != 1 || next.Rows[0].ID != orderedIDs[1] || next.NextBeforeID != nil {
		t.Fatalf("chronological cursor: %+v", next)
	}
	newest, err := f.db.TeacherHomeworkPage(f.ctx, teacher.ID, HomeworkFilter{Tab: "review", Sort: "newest", Limit: 1})
	must(err)
	if len(newest.Rows) != 1 || newest.Rows[0].ID != orderedIDs[1] {
		t.Fatalf("newest pending: %+v", newest)
	}
	must(f.db.UnlinkTeacherStudent(f.ctx, teacher.ID, page.Rows[0].StudentID))
	afterUnlink, err := f.db.ListTeacherHomework(f.ctx, teacher.ID, 0, *page.NextBeforeID, 1, false)
	must(err)
	if len(afterUnlink.Rows) != 1 || afterUnlink.Rows[0].ID != previous.ID {
		t.Fatalf("unlinked recipient moved an already displayed distribution behind the cursor: %+v", afterUnlink)
	}
}
