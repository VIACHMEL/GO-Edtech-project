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
	f.json("GET", adminAPI+"overview", token, nil, 200)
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
	diagnostics := decodeCRMTest[struct{ Imports []db.AdminImportRun }](t,
		f.json("GET", adminAPI+"imports?source=kompege.ru&errors=1", token, nil, 200))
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
