package main

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
)

func TestExactDistributionAndLessonFilterHTTP(t *testing.T) {
	f := connectedFixture(t)
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	worksheet := f.worksheet()
	group, err := f.store.CreateGroupWithMembers(ctx, db.NewGroup{TeacherID: f.teacher.ID, Name: "Group"}, "oge", []int64{f.student.ID, f.peer.ID})
	must(err)
	key := fmt.Sprintf("2a467c7b-b88f-4345-811a-%012x", f.teacher.ID)
	due := time.Now().Add(time.Hour)
	recipients, err := f.store.AssignWorksheetToGroup(ctx, f.teacher.ID, worksheet.ID, group.ID, key, &due)
	must(err)
	var student, peer *db.Assignment
	for _, row := range recipients {
		if row.StudentID == f.student.ID {
			student = row
		} else {
			peer = row
		}
	}
	attempt, err := f.store.StartOrResumeAttempt(ctx, f.student.ID, student.ID)
	must(err)
	later := due.Add(time.Hour)
	must(f.store.UpdateAssignmentDeadline(ctx, f.teacher.ID, peer.ID, &later))
	must(f.store.SetAssignmentStatus(ctx, f.teacher.ID, peer.ID, "closed"))
	must(f.store.RemoveGroupMember(ctx, group.ID, f.peer.ID))
	// A homework draft and a full page of unstarted assignments must never be shown as lesson work.
	for range 25 {
		f.assignment(worksheet)
	}
	f.account.telegram = &telegramClient{}
	_, err = f.store.Pool.Exec(ctx, "UPDATE users SET telegram_id=$2,telegram_reminders=true WHERE id=$1", f.student.ID, f.student.ID*1000)
	must(err)
	teacher, other, learner := f.tokens[f.teacher.ID], f.tokens[f.other.ID], f.tokens[f.student.ID]
	var lessonPage db.HomeworkPage
	decoded(t, f.json("GET", "/teacher/homework?tab=lesson&limit=1", teacher, nil, 200), &lessonPage)
	if lessonPage.Total != 0 || len(lessonPage.Rows) != 0 {
		t.Fatal("homework draft leaked into lesson work", lessonPage)
	}
	classroom, err := f.store.CreateLesson(ctx, f.teacher.ID, db.LessonInput{
		Title: "Lesson fixture", StudentID: &f.student.ID, StartAt: due, EndAt: due.Add(time.Hour),
	})
	must(err)
	must(f.store.StartLesson(ctx, f.teacher.ID, classroom.ID))
	activity, err := f.store.AddLessonActivity(ctx, f.teacher.ID, classroom.ID, db.LessonActivityInput{WorksheetID: worksheet.ID})
	must(err)
	decoded(t, f.json("GET", "/teacher/homework?tab=lesson&limit=1", teacher, nil, 200), &lessonPage)
	if lessonPage.Total != 1 || len(lessonPage.Rows) != 1 || lessonPage.NextBeforeID != nil ||
		lessonPage.Rows[0].AttemptID != activity.AttemptID || lessonPage.Rows[0].LessonID == nil ||
		*lessonPage.Rows[0].LessonID != classroom.ID {
		t.Fatal("real lesson attempt is missing", lessonPage)
	}
	path := "/teacher/homework?distribution_id=" + key
	var page db.HomeworkPage
	decoded(t, f.json("GET", path, teacher, nil, 200), &page)
	if page.Total != 1 || len(page.Rows) != 2 || page.NextBeforeID != nil {
		t.Fatal(page)
	}
	for _, row := range page.Rows {
		if row.ID == student.ID && (!row.CanRemind || row.AttemptID != attempt.ID || row.Progress == nil || row.Progress.Saved != 0 || row.Progress.Total != 2) {
			t.Fatal(row)
		}
		if row.ID == peer.ID && (row.CanRemind || row.Status != "closed" || row.DueAt == nil || !row.DueAt.Equal(later.Truncate(time.Microsecond))) {
			t.Fatal(row)
		}
	}
	var detail struct {
		CanRemind     bool                 `json:"can_remind"`
		AttemptID     int64                `json:"attempt_id"`
		AttemptStatus string               `json:"attempt_status"`
		Progress      *db.HomeworkProgress `json:"progress"`
	}
	assignmentPath := fmt.Sprintf("/assignments/%d", student.ID)
	decoded(t, f.json("GET", assignmentPath, teacher, nil, 200), &detail)
	if !detail.CanRemind || detail.AttemptID != attempt.ID || detail.AttemptStatus != "draft" || detail.Progress == nil {
		t.Fatal(detail)
	}
	decoded(t, f.json("GET", assignmentPath, learner, nil, 200), &detail)
	if detail.CanRemind {
		t.Fatal("student may not remind")
	}
	f.account.telegram = nil
	decoded(t, f.json("GET", assignmentPath, teacher, nil, 200), &detail)
	if detail.CanRemind {
		t.Fatal("disabled Telegram marked available")
	}
	var work db.GroupWorkPage
	decoded(t, f.json("GET", fmt.Sprintf("/teacher/groups/%d/work", group.ID), teacher, nil, 200), &work)
	if work.Total != 1 || len(work.Rows) != 1 || len(work.Rows[0].Recipients) != 2 {
		t.Fatal(work)
	}
	f.json("GET", path, other, nil, 404)
	f.json("GET", path, learner, nil, 403)
	for _, query := range []string{"distribution_id=", "distribution_id=invalid", "distribution_id=" + key + "&before_id=1", "distribution_id=" + key + "&tab=active"} {
		f.json("GET", "/teacher/homework?"+query, teacher, nil, 400)
	}
	_, err = f.store.SubmitAttempt(ctx, f.student.ID, attempt.ID)
	must(err)
	decoded(t, f.json("GET", "/teacher/homework?tab=lesson&limit=1", teacher, nil, 200), &lessonPage)
	if lessonPage.Total != 1 || len(lessonPage.Rows) != 1 || lessonPage.Rows[0].AttemptID != activity.AttemptID {
		t.Fatal("submitting homework changed the lesson queue", lessonPage)
	}
	decoded(t, f.json("GET", assignmentPath, teacher, nil, 200), &detail)
	if detail.CanRemind || detail.AttemptStatus != "submitted" {
		t.Fatal(detail)
	}
	must(f.store.UnlinkTeacherStudent(ctx, f.teacher.ID, f.peer.ID))
	decoded(t, f.json("GET", path, teacher, nil, 200), &page)
	if len(page.Rows) != 1 {
		t.Fatal("revoked relationship remained visible")
	}
}

func TestDeadlineTimingSurvivesDeadlineChangesHTTP(t *testing.T) {
	f := connectedFixture(t)
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	worksheet := f.worksheet()
	var assignments []*db.Assignment
	for _, offset := range []time.Duration{time.Hour, -time.Hour, 0} {
		assignment := f.assignment(worksheet)
		assignments = append(assignments, assignment)
		if offset != 0 {
			due := time.Now().Add(offset)
			must(f.store.UpdateAssignmentDeadline(ctx, f.teacher.ID, assignment.ID, &due))
		}
		attempt, err := f.store.StartOrResumeAttempt(ctx, f.student.ID, assignment.ID)
		must(err)
		_, err = f.store.SubmitAttempt(ctx, f.student.ID, attempt.ID)
		must(err)
		f.markPartTwo(attempt.ID, false)
		must(f.store.PublishAttemptResult(ctx, f.teacher.ID, attempt.ID))
	}
	read := func() db.ResultSummary {
		var result db.ResultSummary
		decoded(t, f.json("GET", "/results/summary", f.tokens[f.teacher.ID], nil, 200), &result)
		return result
	}
	before := read()
	if before.Timed != 2 || before.OnTime != 1 || before.TimingUnknown != 0 {
		t.Fatal(before)
	}
	must(f.store.UpdateAssignmentDeadline(ctx, f.teacher.ID, assignments[0].ID, nil))
	future := time.Now().Add(24 * time.Hour)
	must(f.store.UpdateAssignmentDeadline(ctx, f.teacher.ID, assignments[1].ID, &future))
	must(f.store.UpdateAssignmentDeadline(ctx, f.teacher.ID, assignments[2].ID, &future))
	after := read()
	if before.Timed != after.Timed || before.OnTime != after.OnTime || !reflect.DeepEqual(before.Weekly, after.Weekly) {
		t.Fatal("deadline change rewrote timing", before, after)
	}
	_, err := f.store.Pool.Exec(ctx, "UPDATE attempts SET had_deadline=NULL WHERE assignment_id=$1", assignments[0].ID)
	must(err)
	unknown := read()
	if unknown.TimingUnknown != 1 || unknown.Timed != 1 || unknown.OnTime != 0 {
		t.Fatal(unknown)
	}
}

func TestWorksheetDifficultyUsesSelectedTasksCurrentLevelsHTTP(t *testing.T) {
	f := connectedFixture(t)
	ctx := context.Background()
	worksheet := f.worksheet()
	levels := func(first, second any) {
		t.Helper()
		for i, level := range []any{first, second} {
			if _, err := f.store.Pool.Exec(ctx, "UPDATE tasks SET metadata=jsonb_build_object('difficulty',$2::text) WHERE id=$1", f.tasks[i], level); err != nil {
				t.Fatal(err)
			}
		}
	}
	read := func(want *string) {
		t.Helper()
		var page struct {
			Worksheets []struct {
				ID         int64
				Difficulty *string `json:"difficulty"`
			}
		}
		decoded(t, f.json("GET", "/teacher/worksheets", f.tokens[f.teacher.ID], nil, 200), &page)
		if len(page.Worksheets) != 1 || page.Worksheets[0].ID != worksheet.ID || !reflect.DeepEqual(page.Worksheets[0].Difficulty, want) {
			t.Fatal(page)
		}
	}
	levels("base", "high")
	advanced := "advanced"
	read(&advanced)
	levels("base", "advanced")
	read(&advanced)
	levels("advanced", "high")
	high := "high"
	read(&high)
	levels("unknown", nil)
	read(nil)
	levels("base", "unknown")
	base := "base"
	read(&base)
	// A new current version does not replace worksheet_items.task_version_id.
	oldVersion := int64(0)
	if err := f.store.Pool.QueryRow(ctx, "SELECT task_version_id FROM worksheet_items WHERE worksheet_id=$1 ORDER BY position LIMIT 1", worksheet.ID).Scan(&oldVersion); err != nil {
		t.Fatal(err)
	}
	task, err := f.store.GetTask(ctx, f.tasks[0])
	if err != nil {
		t.Fatal(err)
	}
	task.ContentText = "Updated task condition"
	task.Metadata = map[string]any{"difficulty": "high"}
	updated, err := f.store.AddTask(ctx, task)
	if err != nil {
		t.Fatal(err)
	}
	if updated.VersionID == oldVersion {
		t.Fatal("test did not create a new version")
	}
	read(&high)
	var pinned int64
	if err := f.store.Pool.QueryRow(ctx, "SELECT task_version_id FROM worksheet_items WHERE worksheet_id=$1 ORDER BY position LIMIT 1", worksheet.ID).Scan(&pinned); err != nil || pinned != oldVersion {
		t.Fatal("selected version changed", err)
	}
}

func TestRelatedBlocksUseProvenanceAndNeverExposeAnswersHTTP(t *testing.T) {
	f := connectedFixture(t)
	ctx := context.Background()
	add := func(site, subject, exam, url, text string, number int, metadata map[string]any) int64 {
		t.Helper()
		task, err := f.store.AddTask(ctx, &db.Task{SourceSite: site, SourceURL: url, Subject: subject, ExamType: exam, TaskNumber: number, ContentText: text, Answer: "PRIVATE_REFERENCE_ANSWER", Metadata: metadata})
		if err != nil {
			t.Fatal(err)
		}
		f.tasks = append(f.tasks, task.TaskID)
		return task.TaskID
	}
	read := func(id int64) *db.RelatedTaskBlock {
		t.Helper()
		response := f.json("GET", fmt.Sprintf("/teacher/tasks?view=catalog&id=%d&limit=1", id), f.tokens[f.teacher.ID], nil, 200)
		if strings.Contains(response.Body.String(), "PRIVATE_REFERENCE_ANSWER") {
			t.Fatal("reference answer leaked")
		}
		var page struct {
			Tasks []struct {
				Block *db.RelatedTaskBlock `json:"related_block"`
			}
		}
		decoded(t, response, &page)
		if len(page.Tasks) != 1 {
			t.Fatal(page)
		}
		return page.Tasks[0].Block
	}
	for set := range 2 {
		parent := fmt.Sprintf("https://kompege.ru/api/v1/task/%d", f.teacher.ID*100+int64(set+1))
		common := fmt.Sprintf("Common game rules %d", set)
		ids := []int64{add("kompege.ru", "informatics", "ege", parent, common, 19, nil), add("kompege.ru", "informatics", "ege", parent+"#20", "Question 20", 20, nil), add("kompege.ru", "informatics", "ege", parent+"#21", "Question 21", 21, nil)}
		block := read(ids[1])
		if block == nil || block.CommonText != common || len(block.Tasks) != 3 {
			t.Fatal(block)
		}
		response := f.json("GET", fmt.Sprintf("/teacher/tasks?view=catalog&id=%d", ids[1]), f.tokens[f.teacher.ID], nil, 200)
		var nested struct {
			Tasks []struct {
				Conditions []struct {
					Number int    `json:"task_number"`
					Text   string `json:"content_text"`
				} `json:"related_conditions"`
			} `json:"tasks"`
		}
		decoded(t, response, &nested)
		if got := nested.Tasks[0].Conditions; len(got) != 2 || got[0].Number != 19 || got[0].Text != common || got[1].Number != 21 || got[1].Text != "Question 21" {
			t.Fatalf("unexpected sibling conditions: %+v", got)
		}
		for i, task := range block.Tasks {
			if task.ID != ids[i] || task.TaskNumber != 19+i {
				t.Fatal(block)
			}
		}
	}
	var first int64
	for set := range 2 {
		meta := map[string]any{"related_block_id": fmt.Sprintf("set-%d", set), "related_block_common_text": fmt.Sprintf("Map %d", set)}
		ids := []int64{}
		for number := 1; number <= 5; number++ {
			ids = append(ids, add("3.shkolkovo.online", "math", "oge", fmt.Sprintf("https://3.shkolkovo.online/catalog/%d/%d", f.teacher.ID*10+int64(set), number), "Question", number, meta))
		}
		if set == 0 {
			first = ids[0]
		}
		block := read(ids[2])
		if block == nil || len(block.Tasks) != 5 || block.CommonText != fmt.Sprintf("Map %d", set) {
			t.Fatal(block)
		}
		for i, task := range block.Tasks {
			if task.ID != ids[i] || task.TaskNumber != i+1 {
				t.Fatal(block)
			}
		}
	}
	// A shared section and consecutive numbers are not proof of a shared block.
	unknown := add("3.shkolkovo.online", "math", "oge", fmt.Sprintf("https://3.shkolkovo.online/catalog/%d/999", f.teacher.ID), "Unknown group", 1, map[string]any{"section_url": "same-section"})
	if read(unknown) != nil {
		t.Fatal("invented block")
	}
	add("3.shkolkovo.online", "math", "oge", fmt.Sprintf("https://3.shkolkovo.online/catalog/%d/duplicate", f.teacher.ID), "Duplicate number", 1, map[string]any{"related_block_id": "set-0", "related_block_common_text": "Map 0"})
	if read(first) != nil {
		t.Fatal("ambiguous block returned")
	}
	f.json("GET", "/teacher/tasks?view=catalog", f.tokens[f.student.ID], nil, 403)
}
