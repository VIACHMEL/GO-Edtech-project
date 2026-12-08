package main

import (
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
)

func createAdmin(ctx context.Context, store *db.DB, email string, input io.Reader) error {
	raw, err := io.ReadAll(io.LimitReader(input, 131))
	if err != nil {
		return err
	}
	password := strings.TrimSuffix(strings.TrimSuffix(string(raw), "\n"), "\r")
	hash, err := hashPassword(password)
	if err != nil {
		return err
	}
	return store.CreateAdmin(ctx, email, hash)
}

func registerAdmin(mux *http.ServeMux, store *db.DB) {
	// Administrator tokens are resolved exclusively by the administrator routes.
	adminSessions := &sessions{values: make(map[string]session)}
	mux.HandleFunc("POST /api/v1/admin/login", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		loginForRole(w, r, store, adminSessions, true)
	})
	protectedActor := func(handler func(http.ResponseWriter, *http.Request, *db.User)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			user, err := currentUser(r, store, adminSessions)
			if err != nil {
				sendError(w, err)
				return
			}
			if user.Role != "admin" {
				sendJSON(w, http.StatusForbidden, map[string]string{"error": "Требуется роль администратора"})
				return
			}
			handler(w, r, user)
		}
	}
	protected := func(handler http.HandlerFunc) http.HandlerFunc {
		return protectedActor(func(w http.ResponseWriter, r *http.Request, _ *db.User) { handler(w, r) })
	}
	mux.HandleFunc("POST /api/v1/admin/logout", protected(func(w http.ResponseWriter, r *http.Request) {
		adminSessions.mu.Lock()
		delete(adminSessions.values, strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		adminSessions.mu.Unlock()
		sendJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("GET /api/v1/admin/overview", protected(func(w http.ResponseWriter, r *http.Request) {
		counts, active, err := store.AdminUserCounts(r.Context())
		if err != nil {
			sendError(w, err)
			return
		}
		runs, err := store.AdminImportRuns(r.Context(), "", false, 1)
		if err != nil {
			sendError(w, err)
			return
		}
		sources := make(map[string]db.AdminImportRun)
		for _, source := range []string{"kompege.ru", "3.shkolkovo.online"} {
			latest, err := store.AdminImportRuns(r.Context(), source, false, 1)
			if err != nil {
				sendError(w, err)
				return
			}
			if len(latest) > 0 {
				sources[source] = latest[0]
			}
		}
		bank, err := store.AdminBankCounts(r.Context())
		if err != nil {
			sendError(w, err)
			return
		}
		sendJSON(w, http.StatusOK, map[string]any{"users": counts, "active_users": active, "imports": runs, "sources": sources, "bank": bank})
	}))
	mux.HandleFunc("GET /api/v1/admin/users", protected(func(w http.ResponseWriter, r *http.Request) {
		params := r.URL.Query()
		query, role, status := strings.TrimSpace(params.Get("q")), params.Get("role"), params.Get("status")
		before, limit, err := pageParameters(r)
		if err != nil || len(query) > 160 || (role != "" && role != "admin" && role != "teacher" && role != "student") ||
			(status != "" && status != "active" && status != "disabled") {
			sendError(w, db.ErrValidation)
			return
		}
		users, err := store.AdminUsers(r.Context(), query, role, status, before, limit+1)
		if err != nil {
			sendError(w, err)
			return
		}
		var next int64
		if len(users) > limit {
			users = users[:limit]
			next = users[len(users)-1].ID
		}
		sendJSON(w, http.StatusOK, map[string]any{"users": users, "next": next})
	}))
	mux.HandleFunc("GET /api/v1/admin/users/{id}", protectedActor(func(w http.ResponseWriter, r *http.Request, actor *db.User) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id < 1 {
			sendError(w, db.ErrNotFound)
			return
		}
		user, err := store.AdminUser(r.Context(), id)
		if err != nil {
			sendError(w, err)
			return
		}
		self := user.ID == actor.ID
		var otherAdmin bool
		if self {
			otherAdmin, err = store.HasAnotherActiveAdmin(r.Context(), user.ID)
			if err != nil {
				sendError(w, err)
				return
			}
		}
		sendJSON(w, http.StatusOK, struct {
			db.AdminUser
			Self       bool `json:"self"`
			OtherAdmin bool `json:"other_admin"`
		}{user, self, otherAdmin})
	}))
	mux.HandleFunc("POST /api/v1/admin/users/{id}/actions", protectedActor(func(w http.ResponseWriter, r *http.Request, actor *db.User) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id < 1 {
			sendError(w, db.ErrNotFound)
			return
		}
		var input struct {
			Action    string `json:"action"`
			ConfirmID string `json:"confirm_id"`
		}
		if !readJSON(w, r, &input) {
			return
		}
		if input.Action == "delete" && input.ConfirmID != strconv.FormatInt(id, 10) {
			sendJSON(w, http.StatusBadRequest, map[string]string{"error": "Введите ID удаляемого аккаунта"})
			return
		}
		err = store.ChangeAdminAccount(r.Context(), actor.ID, id, actor.AuthVersion, input.Action)
		if errors.Is(err, db.ErrAdminAccountChange) {
			sendJSON(w, http.StatusForbidden, map[string]string{"error": "Действие недоступно: последнему активному администратору нужно сохранить доступ"})
			return
		}
		if err != nil {
			sendError(w, err)
			return
		}
		log.Printf("admin account action=%s actor_id=%d target_id=%d", input.Action, actor.ID, id)
		sendJSON(w, http.StatusOK, map[string]bool{"ok": true, "session_revoked": id == actor.ID && input.Action != "activate"})
	}))
	mux.HandleFunc("POST /api/v1/admin/users/{id}/password", protectedActor(func(w http.ResponseWriter, r *http.Request, actor *db.User) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id < 1 {
			sendError(w, db.ErrNotFound)
			return
		}
		var input struct {
			Password string `json:"password"`
		}
		if !readJSON(w, r, &input) {
			return
		}
		hash, err := hashPassword(input.Password)
		if errors.Is(err, db.ErrValidation) {
			sendJSON(w, http.StatusBadRequest, map[string]string{"error": "Пароль должен содержать от 8 до 128 байт."})
			return
		}
		if err != nil {
			sendError(w, err)
			return
		}
		err = store.ReplaceUserPasswordAsAdmin(r.Context(), actor.ID, id, actor.AuthVersion, hash)
		switch {
		case errors.Is(err, db.ErrAdminAccountChange):
			sendError(w, errUnauthorized)
			return
		case errors.Is(err, db.ErrNotFound):
			sendError(w, err)
			return
		case err != nil:
			log.Printf("admin account action=replace_password actor_id=%d target_id=%d failed", actor.ID, id)
			sendJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Не удалось заменить пароль."})
			return
		}
		log.Printf("admin account action=replace_password actor_id=%d target_id=%d", actor.ID, id)
		sendJSON(w, http.StatusOK, map[string]bool{"ok": true, "session_revoked": id == actor.ID})
	}))
	mux.HandleFunc("GET /api/v1/admin/imports", protected(func(w http.ResponseWriter, r *http.Request) {
		source := r.URL.Query().Get("source")
		if source != "" && source != "kompege.ru" && source != "3.shkolkovo.online" {
			sendError(w, db.ErrValidation)
			return
		}
		runs, err := store.AdminImportRuns(r.Context(), source, r.URL.Query().Get("errors") == "1", 50)
		if err != nil {
			sendError(w, err)
			return
		}
		bank, err := store.AdminBankCounts(r.Context())
		if err != nil {
			sendError(w, err)
			return
		}
		sendJSON(w, http.StatusOK, map[string]any{"imports": runs, "bank": bank})
	}))
}
