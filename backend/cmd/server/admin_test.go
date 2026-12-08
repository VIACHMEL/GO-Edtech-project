package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
)

func TestAdminSessionIsolationAndImportDiagnostics(t *testing.T) {
	f := connectedFixture(t)
	ctx := context.Background()
	const password = "admin-fixture-password"
	address := fmt.Sprintf("admin-%d@example.invalid", time.Now().UnixNano())
	if err := createAdmin(ctx, f.store, address, strings.NewReader(password+"\r\n")); err != nil {
		t.Fatal(err)
	}
	admin, err := f.store.GetUserForLogin(ctx, address)
	if err != nil {
		t.Fatal(err)
	}
	f.users = append(f.users, admin.ID)
	registerAdmin(f.mux, f.store)
	f.mux.HandleFunc("POST /api/v1/register", func(w http.ResponseWriter, r *http.Request) {
		register(w, r, f.store)
	})
	registerCRM(f.mux, f.store, f.account.sessions)

	const adminAPI = "/admin/"
	f.json("GET", adminAPI+"overview", f.tokens[f.teacher.ID], nil, 401)
	f.json("GET", adminAPI+"users", f.tokens[f.student.ID], nil, 401)
	f.json("POST", adminAPI+"login", "", map[string]string{"email": f.teacher.Email, "password": "fixture-password"}, 401)
	f.json("POST", "/login", "", map[string]string{"email": address, "password": password}, 403)
	f.json("POST", "/register", "", map[string]string{
		"email": "self-appointed-" + address, "name": "Unauthorized", "role": "admin", "password": password,
	}, 400)
	token := decodeCRMTest[map[string]string](t, f.json("POST", adminAPI+"login", "",
		map[string]string{"email": address, "password": password}, 200))["token"]
	f.json("GET", "/teacher/crm/summary", token, nil, 401)
	bankBefore := decodeCRMTest[struct{ Bank db.AdminBankCounts }](t,
		f.json("GET", adminAPI+"overview", token, nil, 200)).Bank
	source := fmt.Sprintf("bank-test-%d.example.invalid", admin.ID)
	task := &db.Task{SourceURL: "https://" + source + "/task", SourceSite: source,
		Subject: "informatics", TaskNumber: 1, ExamType: "ege", TaskType: "short_answer",
		ContentText: "Задание", Answer: "1"}
	saved, err := f.store.AddTask(ctx, task)
	if err != nil {
		t.Fatal(err)
	}
	f.tasks = append(f.tasks, saved.TaskID)
	task.ContentText = "Новая версия задания"
	if next, err := f.store.AddTask(ctx, task); err != nil || next.TaskID != saved.TaskID || next.VersionID == saved.VersionID {
		t.Fatalf("expected a new version of the same task: %+v, %v", next, err)
	}
	users := decodeCRMTest[struct{ Users []db.AdminUser }](t,
		f.json("GET", adminAPI+"users?role=admin&q="+address, token, nil, 200))
	if len(users.Users) != 1 || users.Users[0].ID != admin.ID {
		t.Fatalf("unexpected users: %+v", users)
	}
	f.json("GET", fmt.Sprintf("%susers/%d", adminAPI, admin.ID), token, nil, 200)

	issue := fmt.Sprintf("test-%d", admin.ID)
	expected := errors.New("fixture failure")
	err = f.store.TrackImport(ctx, "kompege.ru", func(report *db.ImportReport) error {
		report.Saved(db.AddTaskResult{WasCreated: true, VersionNum: 1})
		report.Saved(db.AddTaskResult{WasCreated: true, VersionNum: 2})
		report.Issue(issue, "Ошибка тестовой записи")
		return expected
	})
	t.Cleanup(func() {
		if _, err := f.store.Pool.Exec(ctx, "DELETE FROM task_import_runs WHERE details @> jsonb_build_array(jsonb_build_object('ref', $1::text))", issue); err != nil {
			t.Error(err)
		}
	})
	if !errors.Is(err, expected) {
		t.Fatalf("track import: %v", err)
	}
	diagnostics := decodeCRMTest[struct {
		Imports []db.AdminImportRun
		Bank    db.AdminBankCounts
	}](t,
		f.json("GET", adminAPI+"imports?source=kompege.ru&errors=1", token, nil, 200))
	if diagnostics.Bank.Total != bankBefore.Total+1 || diagnostics.Bank.BySource[source] != 1 {
		t.Fatalf("bank should count one task independently of import filters or versions: before=%+v after=%+v", bankBefore, diagnostics.Bank)
	}
	if len(diagnostics.Imports) == 0 {
		t.Fatal("expected import diagnostics")
	}
	run := diagnostics.Imports[0]
	if run.Status != "failed" || run.Added != 1 || run.Updated != 1 || run.Errors != 1 ||
		len(run.Details) != 1 || run.Details[0].Ref != issue {
		t.Fatalf("unexpected import diagnostics: %+v", run)
	}
	f.json("POST", adminAPI+"logout", token, nil, 200)
	f.json("GET", adminAPI+"overview", token, nil, 401)
}

func TestAdminAccountActionsRevokeSessionsAndKeepHistory(t *testing.T) {
	f := connectedFixture(t)
	ctx := context.Background()
	const password = "admin-action-test-password"
	registerAdmin(f.mux, f.store)
	createOperator := func(label string) (int64, string) {
		t.Helper()
		address := fmt.Sprintf("%s-%d@example.invalid", label, time.Now().UnixNano())
		if err := createAdmin(ctx, f.store, address, strings.NewReader(password)); err != nil {
			t.Fatal(err)
		}
		admin, err := f.store.GetUserForLogin(ctx, address)
		if err != nil {
			t.Fatal(err)
		}
		f.users = append(f.users, admin.ID)
		token := decodeCRMTest[map[string]string](t, f.json("POST", "/admin/login", "",
			map[string]string{"email": address, "password": password}, 200))["token"]
		return admin.ID, token
	}
	adminID, operator := createOperator("operator")
	change := func(id int64, token, action, confirm string, status int) {
		t.Helper()
		f.json("POST", fmt.Sprintf("/admin/users/%d/actions", id), token,
			map[string]string{"action": action, "confirm_id": confirm}, status)
	}
	id := f.student.ID
	change(id, f.tokens[f.teacher.ID], "freeze", "", 401)
	change(adminID, operator, "freeze", "", 403)
	otherID, otherOperator := createOperator("operator-peer")
	change(otherID, operator, "freeze", "", 200)
	change(adminID, otherOperator, "freeze", "", 401)
	change(id, operator, "freeze", "", 200)
	f.json("POST", "/login", "", map[string]string{"email": f.student.Email, "password": "fixture-password"}, 401)
	change(id, operator, "activate", "", 200)
	f.json("GET", "/me/account", f.tokens[id], nil, 401)
	f.json("POST", "/login", "", map[string]string{"email": f.student.Email, "password": "fixture-password"}, 200)
	change(id, operator, "delete", "0", 400)
	change(id, operator, "delete", fmt.Sprint(id), 200)
	change(id, operator, "activate", "", 404)
	f.json("GET", fmt.Sprintf("/admin/users/%d", id), operator, nil, 404)
	f.json("POST", "/login", "", map[string]string{"email": f.student.Email, "password": "fixture-password"}, 401)
	user, err := f.store.GetUser(ctx, id)
	if err != nil || user.Name != "Удалённый пользователь" || user.Email == f.student.Email || user.Status != "disabled" {
		t.Fatalf("historical reference: user=%+v err=%v", user, err)
	}
	var links int
	if err := f.store.Pool.QueryRow(ctx, "SELECT count(*) FROM teacher_students WHERE student_id=$1", id).Scan(&links); err != nil || links != 2 {
		t.Fatalf("historical links=%d err=%v", links, err)
	}
	change(otherID, operator, "activate", "", 200)
	change(adminID, operator, "freeze", "", 200)
	f.json("GET", "/admin/overview", operator, nil, 401)
}
