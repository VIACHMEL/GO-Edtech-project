package main

import (
	"context"
	"fmt"
	"testing"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
)

func TestKnowledgeVideoAudience(t *testing.T) {
	f := connectedFixture(t)
	registerKnowledge(f.mux, f.store, f.account.sessions)
	t.Cleanup(func() {
		if _, err := f.store.Pool.Exec(context.Background(), "DELETE FROM knowledge_videos WHERE teacher_id=ANY($1)", f.users); err != nil {
			t.Error(err)
		}
	})
	teacher, other := f.tokens[f.teacher.ID], f.tokens[f.other.ID]
	student, peer := f.tokens[f.student.ID], f.tokens[f.peer.ID]
	const teacherPath = "/teacher/knowledge/videos"
	const studentPath = "/student/knowledge/videos"

	input := db.KnowledgeVideoInput{Title: "Разбор варианта", URL: "javascript:alert(1)"}
	f.json("POST", teacherPath, teacher, input, 400)
	input.URL = "https://example.invalid/video?id=1"
	var saved map[string]int64
	decoded(t, f.json("POST", teacherPath, teacher, input, 201), &saved)
	videoPath := fmt.Sprintf("%s/%d", teacherPath, saved["id"])
	assertStudentList := func(token string, count int) {
		t.Helper()
		var videos []db.KnowledgeVideo
		decoded(t, f.json("GET", studentPath, token, nil, 200), &videos)
		if len(videos) != count || count != 0 && (videos[0].ID != saved["id"] || len(videos[0].StudentIDs) > 0) {
			t.Fatalf("unexpected student videos: %+v", videos)
		}
	}
	assertStudentList(student, 0)
	f.json("GET", studentPath, "", nil, 401)
	f.json("GET", teacherPath, student, nil, 403)
	f.json("GET", videoPath, other, nil, 404)
	input.Revision = 1
	input.StudentIDs = []int64{f.student.ID}
	f.json("PUT", videoPath, other, input, 404)
	input.StudentIDs = []int64{f.student.ID, f.other.ID}
	f.json("PUT", videoPath, teacher, input, 400)
	assertStudentList(student, 0)
	input.StudentIDs = []int64{f.student.ID}
	f.json("PUT", videoPath, teacher, input, 200)
	assertStudentList(student, 1)
	assertStudentList(peer, 0)

	input.StudentIDs = nil
	f.json("PUT", videoPath, teacher, input, 409)
	assertStudentList(student, 1)
	if _, err := f.store.Pool.Exec(context.Background(),
		"UPDATE teacher_students SET status='removed' WHERE teacher_id=$1 AND student_id=$2", f.teacher.ID, f.student.ID); err != nil {
		t.Fatal(err)
	}
	assertStudentList(student, 0)
	if err := f.store.LinkTeacherStudent(context.Background(), f.teacher.ID, f.student.ID); err != nil {
		t.Fatal(err)
	}
	input.Revision = 2
	f.json("PUT", videoPath, teacher, input, 200)
	assertStudentList(student, 0)
}
