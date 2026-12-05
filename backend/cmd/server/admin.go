package main

import (
	"context"
	"io"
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
	protected := func(handler http.HandlerFunc) http.HandlerFunc {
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
			handler(w, r)
		}
	}
	mux.HandleFunc("POST /api/v1/admin/logout", protected(func(w http.ResponseWriter, r *http.Request) {
		adminSessions.mu.Lock()
		delete(adminSessions.values, strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		adminSessions.mu.Unlock()
		sendJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("GET /api/v1/admin/overview", protected(func(w http.ResponseWriter, r *http.Request) {
		counts, err := store.AdminUserCounts(r.Context())
		if err != nil {
			sendError(w, err)
			return
		}
		runs, err := store.AdminImportRuns(r.Context(), "", false, 1)
		if err != nil {
			sendError(w, err)
			return
		}
		sendJSON(w, http.StatusOK, map[string]any{"users": counts, "imports": runs})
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
	mux.HandleFunc("GET /api/v1/admin/users/{id}", protected(func(w http.ResponseWriter, r *http.Request) {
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
		sendJSON(w, http.StatusOK, user)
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
		sendJSON(w, http.StatusOK, map[string]any{"imports": runs})
	}))
}
