package db

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestPublishedResultSummaryIntegration(t *testing.T) {
	f := newBlock1Fixture(t)
	teacher := f.newUser("teacher", "summary-teacher")
	otherTeacher := f.newUser("teacher", "summary-other-teacher")
	student := f.newUser("student", "summary-student")
	peer := f.newUser("student", "summary-peer")
	outsider := f.newUser("student", "summary-outsider")
	teachers := []int64{teacher.ID, otherTeacher.ID}
	var tasks []int64
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		for _, query := range []string{
			"DELETE FROM attempt_answers WHERE worksheet_id IN (SELECT id FROM worksheets WHERE teacher_id = ANY($1))",
			"DELETE FROM attempts WHERE worksheet_id IN (SELECT id FROM worksheets WHERE teacher_id = ANY($1))",
			"DELETE FROM assignments WHERE assigned_by = ANY($1)",
			"DELETE FROM worksheets WHERE teacher_id = ANY($1)",
		} {
			if _, err := f.pool.Exec(ctx, query, teachers); err != nil {
				t.Error(err)
			}
		}
		if _, err := f.pool.Exec(ctx, "DELETE FROM tasks WHERE id = ANY($1::bigint[])", tasks); err != nil {
			t.Error(err)
		}
	})
	must(f.db.LinkTeacherStudent(f.ctx, teacher.ID, student.ID))
	must(f.db.LinkTeacherStudent(f.ctx, teacher.ID, peer.ID))
	must(f.db.LinkTeacherStudent(f.ctx, otherTeacher.ID, student.ID))

	items := make([]DraftItem, 0, 3)
	for i, task := range []struct {
		exam  string
		no    int
		score string
	}{{"oge", 5, "1.00"}, {"ege", 5, "2.00"}, {"", 0, "3.00"}} {
		source := fmt.Sprintf("https://example.test/result-summary/%d/%d", f.stamp, i)
		added, err := f.db.AddTask(f.ctx, &Task{
			SourceURL: source, SourceSite: "test", Subject: "math", TaskNumber: task.no,
			ExamType: task.exam, TaskType: "short_answer", ContentText: source, Answer: "42",
		})
		must(err)
		tasks = append(tasks, added.TaskID)
		items = append(items, DraftItem{TaskVersionID: added.VersionID, MaxScore: task.score})
	}

	worksheets := make(map[int64]*Worksheet)
	for _, id := range teachers {
		revision := int64(0)
		draft, err := f.db.SaveWorksheetDraft(f.ctx, id, 0, SaveDraftInput{
			Title: "Summary worksheet", Subject: "math", MaxAttempts: 1,
			ExpectedRevision: &revision, Publish: true, Items: items,
		})
		must(err)
		worksheets[id] = draft
	}
	assignmentNo := 0
	assign := func(teacherID, studentID int64) *Assignment {
		t.Helper()
		assignmentNo++
		distribution := fmt.Sprintf("490df7fc-12ab-4dcb-aaba-%012x", (f.stamp+int64(assignmentNo))&0xffffffffffff)
		a, err := f.db.AssignWorksheet(f.ctx, teacherID, worksheets[teacherID].ID, studentID, distribution, nil)
		must(err)
		return a
	}
	attempt := func(teacherID, studentID int64, submitted string, publish, correct bool) int64 {
		t.Helper()
		assignment := assign(teacherID, studentID)
		a, err := f.db.StartOrResumeAttempt(f.ctx, studentID, assignment.ID)
		must(err)
		if correct {
			items, err := f.db.ListWorksheetItems(f.ctx, teacherID, worksheets[teacherID].ID)
			must(err)
			_, err = f.db.SaveAnswer(f.ctx, studentID, a.ID, AnswerInput{WorksheetItemID: items[0].ID, Text: "42"})
			must(err)
		}
		_, err = f.db.SubmitAttempt(f.ctx, studentID, a.ID)
		must(err)
		if publish {
			must(f.db.PublishAttemptResult(f.ctx, teacherID, a.ID))
		}
		_, err = f.pool.Exec(f.ctx, `UPDATE attempts SET submitted_at=$2::text::timestamptz,
			result_published_at=CASE WHEN status='reviewed' THEN '2026-12-01T10:00:00Z'::timestamptz END
			WHERE id=$1`, a.ID, submitted)
		must(err)
		return a.ID
	}

	// The oldest assignment has the newest in-range attempt. Two other
	// attempts share the inclusive start timestamp.
	latest := attempt(teacher.ID, student.ID, "2026-11-29T20:59:59.999999Z", true, true)
	tieFirst := attempt(teacher.ID, student.ID, "2026-11-28T21:00:00Z", true, true)
	tieSecond := attempt(teacher.ID, student.ID, "2026-11-28T21:00:00Z", true, true)
	attempt(teacher.ID, student.ID, "2026-11-28T20:59:59.999999Z", true, true)
	attempt(teacher.ID, student.ID, "2026-11-29T21:00:00Z", true, true)
	unpublished := attempt(teacher.ID, student.ID, "2026-11-29T10:00:00Z", false, true)
	peerAttempt := attempt(teacher.ID, peer.ID, "2026-11-29T11:00:00Z", true, false)
	foreign := attempt(otherTeacher.ID, student.ID, "2026-11-29T12:00:00Z", true, false)
	for range 11 {
		assign(teacher.ID, student.ID)
	}

	day := time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)
	for _, id := range []int64{latest, tieFirst, unpublished, peerAttempt} {
		_, e := f.pool.Exec(f.ctx, "UPDATE attempt_answers SET teacher_comment='review' WHERE attempt_id=$1", id)
		must(e)
	}
	for zone, want := range map[string]int{"Europe/Moscow": 2, "UTC": 1} {
		comments, e := f.db.PublishedComments(f.ctx, student.ID, ResultSummaryOptions{Zone: zone, From: &day, To: &day})
		must(e)
		if len(comments) != want {
			t.Fatalf("%s comments=%s", zone, comments)
		}
	}

	options := ResultSummaryOptions{From: &day, To: &day, Limit: 1}
	result, err := f.db.GetResultSummary(f.ctx, teacher.ID, "teacher", options)
	must(err)
	if result.Summary.Count != 4 || result.Summary.Score != "3.00" || result.Summary.Maximum != "24.00" ||
		result.Summary.Percent == nil || *result.Summary.Percent != 13 || len(result.ByStudent) != 2 ||
		len(result.History) != 2 || result.History[0].ID != latest || len(result.Recent) != 0 {
		t.Fatalf("teacher period, aggregate, and latest result: %+v", result)
	}
	if result.Solved != 3 || len(result.Activity) != 1 || result.Activity[0] != (ResultActivityDay{Day: "2026-11-29", Count: 3}) {
		t.Fatalf("submitted activity should count only answered tasks on the Moscow date: %+v", result.Activity)
	}
	if len(result.ByTaskNumber) != 3 ||
		result.ByTaskNumber[0].TaskNumber != nil || result.ByTaskNumber[0].Count != 4 ||
		result.ByTaskNumber[1].TaskNumber == nil || *result.ByTaskNumber[1].TaskNumber != 5 || result.ByTaskNumber[1].ExamType != "ege" ||
		result.ByTaskNumber[2].TaskNumber == nil || *result.ByTaskNumber[2].TaskNumber != 5 || result.ByTaskNumber[2].ExamType != "oge" ||
		result.ByTaskNumber[2].Score != "3.00" {
		t.Fatalf("exam numbers and unclassified positions: %+v", result.ByTaskNumber)
	}

	options.StudentID = &student.ID
	options.Before, options.BeforeID = &result.History[0].SubmittedAt, latest
	result, err = f.db.GetResultSummary(f.ctx, teacher.ID, "teacher", options)
	must(err)
	if result.Summary.Count != 3 || result.Summary.Maximum != "18.00" || len(result.ByStudent) != 1 ||
		len(result.History) != 2 || result.History[0].ID != tieSecond || result.History[1].ID != tieFirst ||
		len(result.Recent) != 3 || result.Recent[0].ID != tieFirst || result.Recent[2].ID != latest {
		t.Fatalf("student filter and stable cursor: %+v", result)
	}
	options.Before, options.BeforeID = &result.History[0].SubmittedAt, tieSecond
	result, err = f.db.GetResultSummary(f.ctx, teacher.ID, "teacher", options)
	must(err)
	if result.Summary.Count != 3 || len(result.History) != 1 || result.History[0].ID != tieFirst {
		t.Fatalf("no duplicate attempts across a timestamp tie: %+v", result)
	}

	options.StudentID = &outsider.ID
	if _, err := f.db.GetResultSummary(f.ctx, teacher.ID, "teacher", options); !errors.Is(err, ErrNotFound) {
		t.Fatalf("teacher could filter to student without an active link: %v", err)
	}
	options.StudentID, options.Before, options.BeforeID = nil, nil, 0
	must(f.db.UnlinkTeacherStudent(f.ctx, teacher.ID, student.ID))
	result, err = f.db.GetResultSummary(f.ctx, teacher.ID, "teacher", options)
	must(err)
	if result.Summary.Count != 1 || result.History[0].StudentID != peer.ID {
		t.Fatalf("teacher summary kept unlinked student: %+v", result)
	}
	result, err = f.db.GetResultSummary(f.ctx, student.ID, "student", options)
	must(err)
	if result.Summary.Count != 4 || len(result.History) != 2 || result.History[1].ID != foreign || len(result.ByStudent) != 0 {
		t.Fatalf("student could not see their own published history: %+v", result)
	}
}
