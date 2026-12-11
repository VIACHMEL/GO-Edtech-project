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
		Subject: "math", TaskNumber: 21, ExamType: "oge", TaskType: "short_answer", ContentText: "Example", Answer: "42",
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
		Title: "Lesson practice", Subject: "math", MaxAttempts: 1, ExpectedRevision: &revision, Publish: true,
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
		submitted, err := f.db.SubmitAttempt(f.ctx, student.ID, activity.AttemptID)
		must(err)
		if submitted.Status != "submitted" {
			t.Fatalf("empty lesson work not submitted: %+v", submitted)
		}
		review, err := f.db.GetTeacherLiveState(f.ctx, teacher.ID, activity.AttemptID)
		must(err)
		if len(review) != 1 || review[0].GradeStatus != "pending" || review[0].CanAutoGrade {
			t.Fatalf("incorrect implicit grade for mislabeled OGE second part: %+v", review)
		}
		if e := f.db.AutoGradeAnswer(f.ctx, teacher.ID, activity.AttemptID, review[0].WorksheetItemID, review[0].AnswerRevision); !errors.Is(e, ErrValidation) {
			t.Fatalf("explicit automatic grade bypassed exam part: %v", e)
		}
		if e := f.db.PublishAttemptResult(f.ctx, teacher.ID, activity.AttemptID); !errors.Is(e, ErrIncompleteGrading) {
			t.Fatalf("published before manual grade: %v", e)
		}
		latest, err := f.db.GetLessonRoom(f.ctx, student.ID, lesson.ID, "student")
		must(err)
		seen := false
		for _, a := range latest.Activities {
			if a.AttemptID == activity.AttemptID && a.Status == "submitted" {
				seen = true
			}
		}
		if !seen {
			t.Fatal("lesson activity status missing after submission")
		}
	}
	queue, err := f.db.TeacherHomeworkPage(f.ctx, teacher.ID, HomeworkFilter{Tab: "lesson", StudentID: student.ID, Limit: 10})
	must(err)
	if queue.Total != 2 || len(queue.Rows) != 2 {
		t.Fatalf("started lesson queue: %+v", queue)
	}
	for _, row := range queue.Rows {
		if row.LessonID == nil || *row.LessonID != lesson.ID || row.AttemptID == 0 || row.StudentID != student.ID {
			t.Fatalf("incorrect room target: %+v", row)
		}
	}
	homeworkQueue, err := f.db.TeacherHomeworkPage(f.ctx, teacher.ID, HomeworkFilter{Tab: "review", Limit: 10})
	must(err)
	if homeworkQueue.Total != 0 {
		t.Fatalf("lesson attempt leaked into homework review: %+v", homeworkQueue)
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

func TestGroupLessonRoomSQL(t *testing.T) {
	f := newBlock1Fixture(t)
	teacher := f.newUser("teacher", "group-lesson-teacher")
	foreignTeacher := f.newUser("teacher", "foreign-teacher")
	first := f.newUser("student", "first-student")
	second := f.newUser("student", "second-student")
	late := f.newUser("student", "late-addition")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, learner := range []*User{first, second, late} {
		must(f.db.LinkTeacherStudent(f.ctx, teacher.ID, learner.ID))
	}
	group, err := f.db.CreateGroup(f.ctx, NewGroup{TeacherID: teacher.ID, Name: "Cohort"})
	must(err)
	must(f.db.AddGroupMember(f.ctx, group.ID, first.ID))
	must(f.db.AddGroupMember(f.ctx, group.ID, second.ID))
	task, err := f.db.AddTask(f.ctx, &Task{SourceURL: fmt.Sprintf("https://example.test/lesson-group/%d", f.stamp),
		SourceSite: "test", Subject: "informatics", TaskNumber: 2, ExamType: "ege",
		TaskType: "short_answer", ContentText: "Example", Answer: "42"})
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
		Title: "Group practice", Subject: "informatics", MaxAttempts: 1, ExpectedRevision: &revision, Publish: true,
		Items: []DraftItem{{TaskVersionID: task.VersionID, MaxScore: "1.00"}},
	})
	must(err)
	start := time.Now().UTC().Truncate(time.Minute)
	lesson, err := f.db.CreateLesson(f.ctx, teacher.ID, LessonInput{
		Title: "Group lesson", GroupID: &group.ID, StartAt: start, EndAt: start.Add(time.Hour),
	})
	must(err)
	must(f.db.AddGroupMember(f.ctx, group.ID, late.ID))
	waiting, err := f.db.GetLessonRoom(f.ctx, first.ID, lesson.ID, "student")
	must(err)
	if waiting.StartedAt != nil || len(waiting.Activities) != 0 {
		t.Fatalf("unexpected waiting room: %+v", waiting)
	}
	if _, err := f.db.GetLessonRoom(f.ctx, late.ID, lesson.ID, "student"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("later roster addition can enter the room: %v", err)
	}
	if err := f.db.StartLesson(f.ctx, first.ID, lesson.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("learner can start room: %v", err)
	}
	if err := f.db.StartLesson(f.ctx, foreignTeacher.ID, lesson.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another teacher can start room: %v", err)
	}
	draft := LessonActivityInput{StudentID: first.ID, WorksheetID: worksheet.ID}
	must(f.db.PrepareLessonMaterial(f.ctx, teacher.ID, lesson.ID, 0, draft))
	must(f.db.PrepareLessonMaterial(f.ctx, teacher.ID, lesson.ID, 0, draft))
	teacherPlan, err := f.db.GetLessonRoom(f.ctx, teacher.ID, lesson.ID, "teacher")
	must(err)
	if len(teacherPlan.Prepared) != 1 || teacherPlan.Prepared[0].StudentID != first.ID {
		t.Fatalf("private plan: %+v", teacherPlan)
	}
	beforeStart, err := f.db.GetLessonRoom(f.ctx, first.ID, lesson.ID, "student")
	must(err)
	if len(beforeStart.Prepared) != 0 || len(beforeStart.Activities) != 0 {
		t.Fatal("plan must not be issued before start")
	}
	var assigned int
	must(f.pool.QueryRow(f.ctx, "SELECT count(*) FROM assignments WHERE lesson_id=$1", lesson.ID).Scan(&assigned))
	if assigned != 0 {
		t.Fatal("staging issued assignments")
	}
	must(f.db.PrepareLessonMaterial(f.ctx, teacher.ID, lesson.ID, teacherPlan.Prepared[0].ID, LessonActivityInput{}))
	must(f.db.PrepareLessonMaterial(f.ctx, teacher.ID, lesson.ID, 0, draft))
	must(f.db.StartLesson(f.ctx, teacher.ID, lesson.ID))
	must(f.db.StartLesson(f.ctx, teacher.ID, lesson.ID))
	groupView, err := f.db.GetLessonRoom(f.ctx, teacher.ID, lesson.ID, "teacher")
	must(err)
	if len(groupView.Prepared) != 0 || len(groupView.Activities) != 1 || groupView.Activities[0].StudentID != first.ID {
		t.Fatalf("plan not issued once to the intended student: %+v", groupView)
	}
	if len(groupView.Participants) != 2 {
		t.Fatalf("roster should contain only the two lesson participants: %+v", groupView.Participants)
	}
	if _, err = f.db.AddLessonActivity(f.ctx, teacher.ID, lesson.ID, LessonActivityInput{WorksheetID: worksheet.ID, StudentID: late.ID}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("out-of-scope recipient accepted: %v", err)
	}
	_, err = f.db.AddLessonActivity(f.ctx, teacher.ID, lesson.ID, LessonActivityInput{WorksheetID: worksheet.ID, StudentID: first.ID})
	must(err)
	otherRoom, err := f.db.GetLessonRoom(f.ctx, second.ID, lesson.ID, "student")
	must(err)
	if len(otherRoom.Activities) != 0 || len(otherRoom.Participants) != 0 {
		t.Fatal("personal assignment or roster leaked to peer")
	}

	for _, input := range []LessonActivityInput{{WorksheetID: worksheet.ID}, {TaskID: task.TaskID}} {
		activity, err := f.db.AddLessonActivity(f.ctx, teacher.ID, lesson.ID, input)
		must(err)
		repeated, err := f.db.AddLessonActivity(f.ctx, teacher.ID, lesson.ID, input)
		must(err)
		if activity.AttemptID != repeated.AttemptID {
			t.Fatalf("repeat created a new attempt: %+v / %+v", activity, repeated)
		}
	}
	teacherRoom, err := f.db.GetLessonRoom(f.ctx, teacher.ID, lesson.ID, "teacher")
	must(err)
	firstRoom, err := f.db.GetLessonRoom(f.ctx, first.ID, lesson.ID, "student")
	must(err)
	secondRoom, err := f.db.GetLessonRoom(f.ctx, second.ID, lesson.ID, "student")
	must(err)
	if len(teacherRoom.Activities) != 4 || len(firstRoom.Activities) != 2 || len(secondRoom.Activities) != 2 {
		t.Fatalf("room scope: teacher=%+v, first=%+v, second=%+v", teacherRoom, firstRoom, secondRoom)
	}
	for i := range firstRoom.Activities {
		firstActivity, secondActivity := firstRoom.Activities[i], secondRoom.Activities[i]
		if firstActivity.WorksheetID != secondActivity.WorksheetID || firstActivity.AttemptID == secondActivity.AttemptID {
			t.Fatalf("shared version, distinct attempts: %+v / %+v", firstActivity, secondActivity)
		}
		if _, err := f.db.GetSolveAttempt(f.ctx, second.ID, firstActivity.AttemptID); !errors.Is(err, ErrNotFound) {
			t.Fatalf("peer can open a personal attempt: %v", err)
		}
		personal, err := f.db.GetSolveAttempt(f.ctx, first.ID, firstActivity.AttemptID)
		must(err)
		peer, err := f.db.GetSolveAttempt(f.ctx, second.ID, secondActivity.AttemptID)
		must(err)
		owner, err := f.db.GetSolveAttempt(f.ctx, teacher.ID, firstActivity.AttemptID)
		must(err)
		if personal.Tasks[0].BoardID == 0 || personal.Tasks[0].BoardID == peer.Tasks[0].BoardID ||
			personal.Tasks[0].BoardID != owner.Tasks[0].BoardID {
			t.Fatalf("boards are not scoped to the teacher–student pair: %+v / %+v / %+v", personal, peer, owner)
		}
		if _, err := f.db.GetBoard(f.ctx, second.ID, personal.Tasks[0].BoardID); !errors.Is(err, ErrNotFound) {
			t.Fatalf("peer can open a personal board: %v", err)
		}
	}
	firstSolve, err := f.db.GetSolveAttempt(f.ctx, first.ID, firstRoom.Activities[0].AttemptID)
	must(err)
	must(f.db.UnlinkTeacherStudent(f.ctx, teacher.ID, first.ID))
	if _, err := f.db.GetBoard(f.ctx, first.ID, firstSolve.Tasks[0].BoardID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unlinked learner can still read board: %v", err)
	}
}
