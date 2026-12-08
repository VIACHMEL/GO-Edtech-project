package main

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestAdminReplacePasswordRevokesSessionsAndResetLinks(t *testing.T) {
	f := connectedFixture(t)
	ctx := context.Background()
	registerAdmin(f.mux, f.store)
	const originalPassword = "admin-password-fixture"
	createOperator := func(label string) (int64, string, string) {
		t.Helper()
		address := fmt.Sprintf("%s-%d@example.invalid", label, time.Now().UnixNano())
		if err := createAdmin(ctx, f.store, address, strings.NewReader(originalPassword)); err != nil {
			t.Fatal(err)
		}
		admin, err := f.store.GetUserForLogin(ctx, address)
		if err != nil {
			t.Fatal(err)
		}
		f.users = append(f.users, admin.ID)
		token := decodeCRMTest[map[string]string](t, f.json("POST", "/admin/login", "",
			map[string]string{"email": address, "password": originalPassword}, 200))["token"]
		return admin.ID, address, token
	}
	adminID, adminEmail, token := createOperator("password-operator")
	otherID, otherEmail, otherToken := createOperator("password-peer")
	change := func(id int64, token, password string, status int) map[string]bool {
		t.Helper()
		response := f.json("POST", fmt.Sprintf("/admin/users/%d/password", id), token, map[string]string{"password": password}, status)
		if status != 200 {
			return nil
		}
		return decodeCRMTest[map[string]bool](t, response)
	}

	id := f.student.ID
	change(id, "", "not-authorized-password", 401)
	change(id, f.tokens[f.teacher.ID], "not-authorized-password", 401)
	change(id, token, "short", 400)
	change(id, token, strings.Repeat("x", 129), 400)
	f.json("GET", "/me/account", f.tokens[id], nil, 200)

	reset, err := f.store.ReservePasswordReset(ctx, f.student.Email)
	if err != nil {
		t.Fatal(err)
	}
	const resetHash = "admin-replacement-test-token-hash"
	if err := f.store.ActivatePasswordReset(ctx, reset, resetHash); err != nil {
		t.Fatal(err)
	}
	const newStudentPassword = "new-student-fixture-password"
	if result := change(id, token, newStudentPassword, 200); !result["ok"] || result["session_revoked"] {
		t.Fatalf("unexpected result for a different account: %v", result)
	}
	f.json("GET", "/me/account", f.tokens[id], nil, 401)
	f.json("GET", "/me/account", f.tokens[f.teacher.ID], nil, 200)
	f.json("POST", "/login", "", map[string]string{"email": f.student.Email, "password": "fixture-password"}, 401)
	f.json("POST", "/login", "", map[string]string{"email": f.student.Email, "password": newStudentPassword}, 200)
	if valid, err := f.store.IsPasswordResetValid(ctx, resetHash); err != nil || valid {
		t.Fatalf("old reset link remains valid: valid=%v err=%v", valid, err)
	}
	accountAction := func(action, confirm string) {
		t.Helper()
		f.json("POST", fmt.Sprintf("/admin/users/%d/actions", id), token,
			map[string]string{"action": action, "confirm_id": confirm}, 200)
	}
	const disabledPassword = "new-disabled-account-password"
	accountAction("freeze", "")
	change(id, token, disabledPassword, 200)
	f.json("POST", "/login", "", map[string]string{"email": f.student.Email, "password": disabledPassword}, 401)
	accountAction("activate", "")
	f.json("POST", "/login", "", map[string]string{"email": f.student.Email, "password": disabledPassword}, 200)
	accountAction("delete", fmt.Sprint(id))
	change(id, token, "deleted-account-password", 404)

	const adminPassword = "new-primary-admin-password"
	const otherPassword = "new-secondary-admin-password"
	change(otherID, token, otherPassword, 200)
	f.json("GET", "/admin/overview", otherToken, nil, 401)
	f.json("POST", "/admin/login", "", map[string]string{"email": otherEmail, "password": originalPassword}, 401)
	f.json("POST", "/admin/login", "", map[string]string{"email": otherEmail, "password": otherPassword}, 200)
	if result := change(adminID, token, adminPassword, 200); !result["ok"] || !result["session_revoked"] {
		t.Fatalf("unexpected result for own account: %v", result)
	}
	f.json("GET", "/admin/overview", token, nil, 401)
	f.json("POST", "/admin/login", "", map[string]string{"email": adminEmail, "password": adminPassword}, 200)
}
