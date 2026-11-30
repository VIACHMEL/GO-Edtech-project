package main

import (
	"net/http"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
)

// registerFrontendAPIStubs keeps the agreed HTTP routes available while their
// implementations are handed over. Read placeholders contain no private data.
func registerFrontendAPIStubs(mux *http.ServeMux, store *db.DB, sessions *sessions) {
	register := func(pattern, role string, reply func() (int, any)) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("X-EdTech-Placeholder", "1")
			if role != "" {
				user, err := currentUser(r, store, sessions)
				if err != nil {
					sendError(w, err)
					return
				}
				if role == "teacher" && user.Role != role {
					sendJSON(w, http.StatusForbidden, map[string]string{"error": "Требуется роль преподавателя"})
					return
				}
			}
			if r.PathValue("id") != "" {
				if _, ok := pathID(w, r, "id"); !ok {
					return
				}
			}
			status, payload := reply()
			sendJSON(w, status, payload)
		})
	}
	data := func(payload any) func() (int, any) {
		return func() (int, any) { return http.StatusOK, payload }
	}
	unavailable := func() (int, any) {
		return http.StatusServiceUnavailable, map[string]string{"error": "Функция пока недоступна. Серверная реализация ожидает подключения."}
	}
	notFound := func() (int, any) {
		return http.StatusNotFound, map[string]string{"error": "Материал не найден"}
	}

	register("GET /api/v1/teacher/overview", "teacher",
		data(db.TeacherDashboard{Activity: []db.DashboardDay{}}))
	register("GET /api/v1/results/summary", "account", data(db.ResultSummary{
		Summary:      db.ResultMetrics{Score: "0", Maximum: "0"},
		ByStudent:    []db.StudentResultMetrics{},
		ByTaskNumber: []db.TaskNumberResultMetrics{},
		History:      []db.ResultHistoryEntry{},
		Recent:       []db.ResultHistoryEntry{},
		Daily:        []db.ResultDay{},
		Weekly:       []db.ResultWeek{},
	}))
	register("GET /api/v1/teacher/homework", "teacher", data(struct {
		db.HomeworkPage
		Placeholder bool `json:"placeholder"`
	}{HomeworkPage: db.HomeworkPage{Rows: []db.HomeworkRow{}}, Placeholder: true}))
	register("POST /api/v1/assignments/{id}/remind", "teacher", unavailable)

	register("GET /api/v1/teacher/students/{id}/settings", "teacher", data(db.StudentCardSettings{}))
	register("PUT /api/v1/teacher/students/{id}/settings", "teacher", unavailable)
	register("POST /api/v1/teacher/students/credentials", "teacher", unavailable)
	register("GET /api/v1/teacher/students/{id}/boards", "teacher", data([]db.StudentBoardCard{}))
	register("GET /api/v1/teacher/groups/{id}/boards", "teacher", data([]db.StudentBoardCard{}))
	register("GET /api/v1/teacher/groups/{id}/work", "teacher", data(db.GroupWorkPage{Rows: []db.HomeworkRow{}}))

	const materials = "/api/v1/teacher/workspace/items"
	register("GET "+materials, "teacher", data([]db.WorkspaceItem{}))
	register("GET "+materials+"/{id}", "teacher", notFound)
	register("GET "+materials+"/{id}/download", "teacher", notFound)
	register("POST "+materials, "teacher", unavailable)
	register("PUT "+materials+"/{id}", "teacher", unavailable)
	register("POST "+materials+"/upload", "teacher", unavailable)

	register("GET /api/v1/me/account", "account", data(db.AccountSettings{}))
	register("PATCH /api/v1/me/account", "account", unavailable)
	register("POST /api/v1/me/password", "account", unavailable)
	register("GET /api/v1/auth/telegram/config", "", data(map[string]any{"enabled": false, "bot_username": ""}))
	register("POST /api/v1/auth/telegram", "", unavailable)
	register("POST /api/v1/me/telegram", "account", unavailable)
	register("DELETE /api/v1/me/telegram", "account", unavailable)
	register("POST /api/v1/auth/password/reset/request", "", unavailable)
	register("POST /api/v1/auth/password/reset/confirm", "", unavailable)
}
