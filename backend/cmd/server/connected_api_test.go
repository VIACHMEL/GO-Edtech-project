package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
	"github.com/jackc/pgx/v5/pgxpool"
)

type apiFixture struct {
	t                             *testing.T
	store                         *db.DB
	account                       *accountAPI
	mux                           *http.ServeMux
	teacher, other, student, peer *db.User
	users, tasks                  []int64
	tokens                        map[int64]string
}

func connectedFixture(t *testing.T) *apiFixture {
	t.Helper()
	dsn := os.Getenv("EDTECH_TEST_DSN")
	if dsn == "" {
		t.Skip("set EDTECH_TEST_DSN for connected API integration tests")
	}
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	if name := config.ConnConfig.Database; name != "edtech_test_db" && !strings.HasSuffix(name, "_test") {
		t.Fatal("use an isolated _test database")
	}
	store, err := db.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	f := &apiFixture{t: t, store: store, mux: http.NewServeMux(), tokens: make(map[int64]string)}
	f.account = &accountAPI{store: store, sessions: &sessions{values: make(map[string]session)},
		mailSlots: make(chan struct{}, 4)}
	t.Cleanup(func() {
		defer store.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		for _, query := range []string{
			"DELETE FROM boards WHERE owner_id=ANY($1)",
			"DELETE FROM attempt_answers WHERE worksheet_id IN (SELECT id FROM worksheets WHERE teacher_id=ANY($1))",
			"DELETE FROM attempts WHERE worksheet_id IN (SELECT id FROM worksheets WHERE teacher_id=ANY($1))",
			"DELETE FROM assignments WHERE assigned_by=ANY($1)",
			"DELETE FROM lessons WHERE teacher_id=ANY($1)",
			"DELETE FROM worksheets WHERE teacher_id=ANY($1)",
			"DELETE FROM group_members WHERE group_id IN (SELECT id FROM groups WHERE teacher_id=ANY($1))",
			"DELETE FROM groups WHERE teacher_id=ANY($1)",
			"DELETE FROM teacher_students WHERE teacher_id=ANY($1) OR student_id=ANY($1)",
			"DELETE FROM users WHERE id=ANY($1)",
		} {
			if _, err := store.Pool.Exec(ctx, query, f.users); err != nil {
				t.Error(err)
			}
		}
		if _, err := store.Pool.Exec(ctx, "DELETE FROM tasks WHERE id=ANY($1)", f.tasks); err != nil {
			t.Error(err)
		}
	})
	hash, err := hashPassword("fixture-password")
	if err != nil {
		t.Fatal(err)
	}
	var profiles []*db.User
	for _, role := range []string{"teacher", "teacher", "student", "student"} {
		user, err := store.CreateUser(context.Background(), db.NewUser{Name: role, Role: role, PasswordHash: hash,
			Email: fmt.Sprintf("api-%d-%d@example.invalid", time.Now().UnixNano(), len(f.users))})
		if err != nil {
			t.Fatal(err)
		}
		f.users = append(f.users, user.ID)
		profiles = append(profiles, user)
		token, err := f.account.sessions.issue(user.ID, user.AuthVersion)
		if err != nil {
			t.Fatal(err)
		}
		f.tokens[user.ID] = token
	}
	f.teacher, f.other, f.student, f.peer = profiles[0], profiles[1], profiles[2], profiles[3]
	for _, student := range []*db.User{f.student, f.peer} {
		if err := store.LinkTeacherStudent(context.Background(), f.teacher.ID, student.ID); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.LinkTeacherStudent(context.Background(), f.other.ID, f.student.ID); err != nil {
		t.Fatal(err)
	}
	f.account.register(f.mux)
	for pattern, handler := range map[string]func(http.ResponseWriter, *http.Request, *db.DB, *sessions){
		"GET /api/v1/teacher/tasks":                         teacherTasks,
		"GET /api/v1/teacher/worksheets":                    worksheets,
		"GET /api/v1/results/summary":                       resultSummary,
		"GET /api/v1/teacher/students/{id}/settings":        studentSettings,
		"PUT /api/v1/teacher/students/{id}/settings":        studentSettings,
		"DELETE /api/v1/teacher/students/{id}":              studentSettings,
		"POST /api/v1/teacher/students/credentials":         studentCredentials,
		"GET /api/v1/teacher/students/{id}/boards":          teacherResources,
		"GET /api/v1/teacher/groups/{id}/boards":            teacherResources,
		"GET /api/v1/teacher/groups/{id}/work":              teacherResources,
		"GET /api/v1/teacher/workspace/items":               workspaceItems,
		"GET /api/v1/teacher/workspace/items/{id}":          workspaceItems,
		"POST /api/v1/teacher/workspace/items":              workspaceItems,
		"PUT /api/v1/teacher/workspace/items/{id}":          workspaceItems,
		"POST /api/v1/teacher/workspace/items/upload":       workspaceUpload,
		"GET /api/v1/teacher/workspace/items/{id}/download": workspaceDownload,
		"POST /api/v1/login":                                login,
	} {
		f.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) { handler(w, r, store, f.account.sessions) })
	}
	f.mux.HandleFunc("GET /api/v1/teacher/homework", func(w http.ResponseWriter, r *http.Request) {
		teacherHomework(w, r, store, f.account.sessions, f.account.telegram != nil)
	})
	f.mux.HandleFunc("GET /api/v1/assignments/{id}", func(w http.ResponseWriter, r *http.Request) {
		assignmentAction(w, r, store, f.account.sessions, f.account.telegram != nil)
	})
	return f
}

func (f *apiFixture) raw(method, path, token, contentType string, body []byte, status int) *httptest.ResponseRecorder {
	f.t.Helper()
	request := httptest.NewRequest(method, "/api/v1"+path, bytes.NewReader(body))
	request.Header.Set("Content-Type", contentType)
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response := httptest.NewRecorder()
	f.mux.ServeHTTP(response, request)
	if response.Code != status {
		f.t.Fatalf("%s %s: got %d, want %d: %s", method, path, response.Code, status, response.Body.String())
	}
	if response.Header().Get("X-EdTech-Placeholder") != "" || response.Header().Get("Cache-Control") != "no-store" {
		f.t.Fatalf("invalid private response headers: %v", response.Header())
	}
	return response
}

func TestUnlinkOnlyCurrentTeacher(t *testing.T) {
	f := connectedFixture(t)
	path := fmt.Sprintf("/teacher/students/%d", f.student.ID)
	teacher, other := f.tokens[f.teacher.ID], f.tokens[f.other.ID]
	f.json("DELETE", path, "", nil, 401)
	f.json("DELETE", path, f.tokens[f.student.ID], nil, 403)
	f.json("DELETE", fmt.Sprintf("/teacher/students/%d", f.peer.ID), other, nil, 404)
	f.json("DELETE", path, teacher, nil, 200)
	f.json("DELETE", path, teacher, nil, 404)
	f.json("GET", path+"/settings", teacher, nil, 404)
	f.json("GET", path+"/settings", other, nil, 200)
	if user, err := f.store.GetUser(context.Background(), f.student.ID); err != nil || user.Status != "active" {
		t.Fatal("student account must remain active", err)
	}
}

func (f *apiFixture) json(method, path, token string, body any, status int) *httptest.ResponseRecorder {
	f.t.Helper()
	var data []byte
	if body != nil {
		var err error
		data, err = json.Marshal(body)
		if err != nil {
			f.t.Fatal(err)
		}
	}
	return f.raw(method, path, token, "application/json", data, status)
}

func decoded(t *testing.T, response *httptest.ResponseRecorder, target any) {
	t.Helper()
	if err := json.Unmarshal(response.Body.Bytes(), target); err != nil {
		t.Fatal(err)
	}
}

func (f *apiFixture) worksheet() *db.Worksheet {
	f.t.Helper()
	var items []db.DraftItem
	for _, number := range []int{1, 20} {
		task, err := f.store.AddTask(context.Background(), &db.Task{
			SourceURL: fmt.Sprintf("https://example.invalid/api/%d/%d", f.teacher.ID, number), SourceSite: "test",
			Subject: "math", ExamType: "oge", TaskNumber: number, TaskType: "short_answer", ContentText: fmt.Sprintf("Task %d", number), Answer: "42"})
		if err != nil {
			f.t.Fatal(err)
		}
		f.tasks = append(f.tasks, task.TaskID)
		items = append(items, db.DraftItem{TaskVersionID: task.VersionID, MaxScore: "1.00"})
	}
	revision := int64(0)
	worksheet, err := f.store.SaveWorksheetDraft(context.Background(), f.teacher.ID, 0, db.SaveDraftInput{
		Title: "Connected API worksheet", Subject: "math", MaxAttempts: 2, ExpectedRevision: &revision, Publish: true, Items: items})
	if err != nil {
		f.t.Fatal(err)
	}
	return worksheet
}

// The shared fixture intentionally contains OGE maths #20. Result/timing tests
// therefore perform the same explicit second-part mark as a real teacher.
func (f *apiFixture) markPartTwo(attemptID int64, full bool) {
	f.t.Helper()
	ctx := context.Background()
	answers, err := f.store.GetTeacherLiveState(ctx, f.teacher.ID, attemptID)
	if err != nil {
		f.t.Fatal(err)
	}
	if len(answers) != 2 || answers[1].GradeStatus != "pending" || answers[1].CanAutoGrade {
		f.t.Fatalf("expected ungraded second part, got %+v", answers)
	}
	a := answers[1]
	score := "0"
	if full {
		score = a.MaxScore
	}
	if err = f.store.ReviewAnswer(ctx, f.teacher.ID, attemptID, a.WorksheetItemID, a.AnswerRevision, score, ""); err != nil {
		f.t.Fatal(err)
	}
}

func (f *apiFixture) assignment(worksheet *db.Worksheet) *db.Assignment {
	f.t.Helper()
	key := fmt.Sprintf("5ec667a1-b116-4ebf-9f86-%012x", time.Now().UnixNano()&0xffffffffffff)
	assignment, err := f.store.AssignWorksheet(context.Background(), f.teacher.ID, worksheet.ID, f.student.ID, key, nil)
	if err != nil {
		f.t.Fatal(err)
	}
	return assignment
}

func TestCardsWorkspaceAndCredentialsHTTP(t *testing.T) {
	f := connectedFixture(t)
	teacher, other, student := f.tokens[f.teacher.ID], f.tokens[f.other.ID], f.tokens[f.student.ID]
	settings := fmt.Sprintf("/teacher/students/%d/settings", f.student.ID)
	f.json("PUT", settings, teacher, map[string]any{"phone": "123", "note": "private note"}, 200)
	f.json("PUT", settings, teacher, map[string]any{"program": "ОГЭ"}, 200)
	var card db.StudentCardSettings
	decoded(t, f.json("GET", settings, teacher, nil, 200), &card)
	if card.Phone != "123" || card.Note != "private note" || card.Program != "ОГЭ" || card.NoteUpdatedAt == nil {
		t.Fatal(card)
	}
	var otherCard db.StudentCardSettings
	decoded(t, f.json("GET", settings, other, nil, 200), &otherCard)
	if otherCard != (db.StudentCardSettings{}) {
		t.Fatal("teacher-specific card leaked", otherCard)
	}
	f.json("PUT", settings, student, map[string]any{"note": "forbidden"}, 403)
	f.json("GET", fmt.Sprintf("/teacher/students/%d/settings", f.other.ID), teacher, nil, 404)
	var note db.WorkspaceItem
	decoded(t, f.json("POST", "/teacher/workspace/items", teacher, map[string]any{
		"kind": "note", "title": "Заметка", "content": map[string]any{"text": "private text"}}, 201), &note)
	path := fmt.Sprintf("/teacher/workspace/items/%d", note.ID)
	f.json("PUT", path, teacher, map[string]any{"kind": "note", "title": "Обновлено", "content": map[string]any{"text": "changed"}, "expected_revision": 1}, 200)
	f.json("PUT", path, teacher, map[string]any{"kind": "note", "title": "Stale", "content": map[string]any{"text": "lost"}, "expected_revision": 1}, 409)
	decoded(t, f.json("GET", path, teacher, nil, 200), &note)
	if note.Revision != 2 || note.Content == nil || *note.Content.Text != "changed" {
		t.Fatal(note)
	}
	f.json("GET", path, other, nil, 404)
	f.json("GET", "/teacher/workspace/items", student, nil, 403)
	f.json("POST", "/teacher/workspace/items", teacher, map[string]any{"kind": "table", "title": "Таблица", "content": map[string]any{"rows": [][]string{{"A", "B"}, {"1", "2"}}}}, 201)
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	upload := func(name string, data []byte, status int) *httptest.ResponseRecorder {
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		writer.WriteField("title", "Учебный файл")
		file, err := writer.CreateFormFile("file", name)
		if err != nil {
			t.Fatal(err)
		}
		file.Write(data)
		writer.Close()
		return f.raw("POST", "/teacher/workspace/items/upload", teacher, writer.FormDataContentType(), body.Bytes(), status)
	}
	var file db.WorkspaceItem
	decoded(t, upload("Урок.png", picture.Bytes(), 201), &file)
	download := fmt.Sprintf("/teacher/workspace/items/%d/download", file.ID)
	response := f.json("GET", download, teacher, nil, 200)
	if !bytes.Equal(response.Body.Bytes(), picture.Bytes()) || response.Header().Get("Content-Type") != "image/png" ||
		!strings.Contains(response.Header().Get("Content-Disposition"), "attachment") {
		t.Fatal("download mismatch")
	}
	f.json("GET", download, other, nil, 404)
	upload("bad.txt", []byte("not an image"), 415)
	upload("large.png", make([]byte, db.WorkspaceFileLimit+100000), 413)
	var credentials struct {
		ID                 int64
		Username, Password string
	}
	decoded(t, f.json("POST", "/teacher/students/credentials", teacher, map[string]any{"name": "Новый ученик", "grade": 9}, 201), &credentials)
	f.users = append(f.users, credentials.ID)
	stored, err := f.store.GetUserForLogin(context.Background(), credentials.Username)
	if err != nil || stored.ID != credentials.ID || stored.PasswordHash == credentials.Password || !checkPassword(credentials.Password, stored.PasswordHash) {
		t.Fatal("generated credentials do not match stored account", err)
	}
	f.json("POST", "/login", "", map[string]any{"login": credentials.Username, "password": credentials.Password}, 200)
	username := fmt.Sprintf("teacher-%d", f.teacher.ID)
	f.json("PATCH", "/me/account", teacher, map[string]any{"username": username}, 200)
	f.json("PATCH", "/me/account", other, map[string]any{"username": username}, 409)
	f.json("POST", "/me/password", teacher, map[string]any{"current_password": "wrong-password", "new_password": "new-password"}, 403)
	var changed struct{ Token string }
	decoded(t, f.json("POST", "/me/password", teacher, map[string]any{"current_password": "fixture-password", "new_password": "new-password"}, 200), &changed)
	f.json("GET", "/me/account", teacher, nil, 401)
	f.json("GET", "/me/account", changed.Token, nil, 200)
}

func TestPublishedStatisticsGroupWorkAndBoardsHTTP(t *testing.T) {
	f := connectedFixture(t)
	ctx := context.Background()
	teacher, other, student := f.tokens[f.teacher.ID], f.tokens[f.other.ID], f.tokens[f.student.ID]
	worksheet := f.worksheet()
	group, err := f.store.CreateGroupWithMembers(ctx, db.NewGroup{TeacherID: f.teacher.ID, Name: "Group"}, "oge", []int64{f.student.ID, f.peer.ID})
	if err != nil {
		t.Fatal(err)
	}
	key := fmt.Sprintf("0984e6e1-2966-496a-97e2-%012x", f.teacher.ID)
	assignments, err := f.store.AssignWorksheetToGroup(ctx, f.teacher.ID, worksheet.ID, group.ID, key, nil)
	if err != nil {
		t.Fatal(err)
	}
	groupPath := fmt.Sprintf("/teacher/groups/%d", group.ID)
	var work db.GroupWorkPage
	decoded(t, f.json("GET", groupPath+"/work", teacher, nil, 200), &work)
	if work.Total != 1 || len(work.Rows) != 1 || work.Rows[0].WorksheetID != worksheet.ID || work.Rows[0].Distribution != key || work.Rows[0].Subject != "math" {
		t.Fatal(work)
	}
	f.json("GET", groupPath+"/work", other, nil, 404)
	var assignment *db.Assignment
	for _, row := range assignments {
		if row.StudentID == f.student.ID {
			assignment = row
		}
	}
	attempt, err := f.store.StartOrResumeAttempt(ctx, f.student.ID, assignment.ID)
	if err != nil {
		t.Fatal(err)
	}
	solve, err := f.store.GetSolveAttempt(ctx, f.student.ID, attempt.ID)
	if err != nil {
		t.Fatal(err)
	}
	boardID := solve.Tasks[1].BoardID
	_, err = f.store.Pool.Exec(ctx, `UPDATE boards SET snapshot='[{"id":"rect","type":"rectangle","x":0,"y":0,"width":20,"height":20}]',snapshot_seq=1 WHERE id=$1`, boardID)
	if err != nil {
		t.Fatal(err)
	}
	var boards []db.StudentBoardCard
	decoded(t, f.json("GET", fmt.Sprintf("/teacher/students/%d/boards", f.student.ID), teacher, nil, 200), &boards)
	if len(boards) != 1 || boards[0].ID != boardID || boards[0].AttemptID != attempt.ID {
		t.Fatal(boards)
	}
	decoded(t, f.json("GET", groupPath+"/boards", teacher, nil, 200), &boards)
	if len(boards) != 1 || boards[0].ID != boardID {
		t.Fatal(boards)
	}
	f.json("GET", groupPath+"/boards", other, nil, 404)
	var summary db.ResultSummary
	decoded(t, f.json("GET", "/results/summary", teacher, nil, 200), &summary)
	if summary.Summary.Count != 0 {
		t.Fatal("unpublished results leaked")
	}
	answers, err := f.store.GetAttemptAnswers(ctx, f.student.ID, attempt.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, answer := range answers {
		if _, err := f.store.SaveAnswer(ctx, f.student.ID, attempt.ID, db.AnswerInput{WorksheetItemID: answer.WorksheetItemID, Text: "42"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.store.SubmitAttempt(ctx, f.student.ID, attempt.ID); err != nil {
		t.Fatal(err)
	}
	f.markPartTwo(attempt.ID, true)
	if err := f.store.PublishAttemptResult(ctx, f.teacher.ID, attempt.ID); err != nil {
		t.Fatal(err)
	}
	second, err := f.store.ReopenAttempt(ctx, f.teacher.ID, assignment.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.SubmitAttempt(ctx, f.student.ID, second.ID); err != nil {
		t.Fatal(err)
	}
	f.markPartTwo(second.ID, false)
	if err := f.store.PublishAttemptResult(ctx, f.teacher.ID, second.ID); err != nil {
		t.Fatal(err)
	}
	decoded(t, f.json("GET", "/results/summary?limit=1", teacher, nil, 200), &summary)
	if summary.Summary.Count != 2 || summary.Summary.Percent == nil || *summary.Summary.Percent != 50 || len(summary.History) != 1 || summary.NextCursor == "" {
		t.Fatal(summary)
	}
	firstID := summary.History[0].ID
	decoded(t, f.json("GET", "/results/summary?limit=1&cursor="+summary.NextCursor, teacher, nil, 200), &summary)
	if summary.Summary.Count != 2 || len(summary.History) != 1 || summary.History[0].ID == firstID || summary.NextCursor != "" {
		t.Fatal(summary)
	}
	decoded(t, f.json("GET", "/results/summary", student, nil, 200), &summary)
	if summary.Summary.Count != 2 || len(summary.ByStudent) != 0 || len(summary.ByTaskNumber) != 2 {
		t.Fatal(summary)
	}
	f.json("GET", fmt.Sprintf("/results/summary?student_id=%d", f.peer.ID), other, nil, 404)
	f.json("GET", fmt.Sprintf("/results/summary?student_id=%d", f.student.ID), student, nil, 400)
	for _, query := range []string{"from=2026-11-31", "from=2026-12-01&to=2026-11-01", "limit=0", "cursor=broken"} {
		f.json("GET", "/results/summary?"+query, teacher, nil, 400)
	}
	if err := f.store.ArchiveGroup(ctx, group.ID, f.teacher.ID); err != nil {
		t.Fatal(err)
	}
	f.json("GET", groupPath+"/work", teacher, nil, 200)
	f.json("GET", groupPath+"/boards", teacher, nil, 200)
}
