package main

import (
	"net/http"
	"strconv"
	"time"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
)

func teacherHomework(w http.ResponseWriter, r *http.Request, store *db.DB, sessions *sessions, telegramEnabled bool) {
	user, err := currentUser(r, store, sessions)
	if err != nil {
		sendError(w, err)
		return
	}
	if user.Role != "teacher" {
		sendJSON(w, http.StatusForbidden, map[string]string{"error": "Требуется роль преподавателя"})
		return
	}
	before, limit, err := pageParameters(r)
	if err != nil {
		sendError(w, err)
		return
	}
	query := r.URL.Query()
	tab := query.Get("tab")
	if tab == "" {
		tab = "deliveries"
	}
	switch tab {
	case "deliveries", "active", "completed", "review", "reviewed", "lesson":
	default:
		sendError(w, db.ErrValidation)
		return
	}
	var student int64
	if raw := query.Get("student_id"); raw != "" {
		student, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || student <= 0 {
			sendError(w, db.ErrValidation)
			return
		}
	}
	distribution := query.Get("distribution_id")
	if query.Has("distribution_id") && (distribution == "" || query.Has("student_id") || query.Has("before_id") || query.Has("limit") || tab != "deliveries") {
		sendError(w, db.ErrValidation)
		return
	}
	page, err := store.TeacherHomeworkPage(r.Context(), user.ID, db.HomeworkFilter{StudentID: student, BeforeID: before, Limit: limit, Tab: tab, Sort: query.Get("sort"), Distribution: distribution, Query: query.Get("q")})
	if err != nil {
		sendError(w, err)
		return
	}
	// БД уже проверила согласие, состояние работы и последнюю попытку.
	for i := range page.Rows {
		page.Rows[i].CanRemind = telegramEnabled && page.Rows[i].CanRemind
	}

	sendJSON(w, http.StatusOK, page)
}

func teacherOverview(w http.ResponseWriter, r *http.Request, store *db.DB, sessions *sessions) {
	user, err := currentUser(r, store, sessions)
	if err != nil {
		sendError(w, err)
		return
	}
	if user.Role != "teacher" {
		sendJSON(w, http.StatusForbidden, map[string]string{"error": "Требуется роль преподавателя"})
		return
	}
	if lessonLocationErr != nil {
		sendError(w, lessonLocationErr)
		return
	}
	data, err := store.TeacherDashboard(r.Context(), user.ID, time.Now().In(lessonLocation))
	if err != nil {
		sendError(w, err)
		return
	}
	sendJSON(w, http.StatusOK, data)
}
