package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/crm"
	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
)

func registerCRM(mux *http.ServeMux, store *db.DB, sessions *sessions) {
	handler := crmHandler{store: crm.Store{DB: store}, sessions: sessions}
	for pattern, route := range map[string]func(http.ResponseWriter, *http.Request, int64) error{
		"GET /api/v1/teacher/crm/summary":         handler.summary,
		"PUT /api/v1/teacher/crm/settings":        handler.settings,
		"GET /api/v1/teacher/crm/students":        handler.students,
		"POST /api/v1/teacher/crm/students":       handler.createStudent,
		"GET /api/v1/teacher/crm/students/{id}":   handler.student,
		"PUT /api/v1/teacher/crm/students/{id}":   handler.updateStudent,
		"GET /api/v1/teacher/crm/entries":         handler.entries,
		"POST /api/v1/teacher/crm/entries":        handler.createEntry,
		"GET /api/v1/teacher/crm/entries/{id}":    handler.entry,
		"PUT /api/v1/teacher/crm/entries/{id}":    handler.updateEntry,
		"DELETE /api/v1/teacher/crm/entries/{id}": handler.voidEntry,
	} {
		mux.HandleFunc(pattern, handler.authorize(route))
	}
}

type crmHandler struct {
	store    crm.Store
	sessions *sessions
}

func (h crmHandler) authorize(route func(http.ResponseWriter, *http.Request, int64) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, err := currentUser(r, h.store.DB, h.sessions)
		if err != nil {
			sendError(w, err)
			return
		}
		if user.Role != "teacher" {
			sendJSON(w, http.StatusForbidden, map[string]string{"error": "Требуется роль преподавателя"})
			return
		}
		if err := route(w, r, user.ID); err != nil {
			switch {
			case errors.Is(err, db.ErrRevisionConflict):
				sendJSON(w, 409, map[string]string{"error": "Запись изменилась. Откройте актуальную версию перед сохранением."})
			case strings.HasPrefix(err.Error(), db.ErrValidation.Error()+": "):
				sendJSON(w, 400, map[string]string{"error": strings.TrimPrefix(err.Error(), db.ErrValidation.Error()+": ")})
			default:
				sendError(w, err)
			}
		}
	}
}

func decodeCRM(w http.ResponseWriter, r *http.Request, input any) error {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	d.DisallowUnknownFields()
	if d.Decode(input) != nil || d.Decode(new(any)) != io.EOF {
		return db.ErrValidation
	}
	return nil
}

func crmPeriod(r *http.Request) crm.Period {
	query := r.URL.Query()
	period := crm.Period{From: query.Get("from"), To: query.Get("to")}
	if period.From == "" && period.To == "" {
		now := time.Now().UTC()
		start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
		period.From = start.Format(crm.DateLayout)
		period.To = start.AddDate(0, 1, -1).Format(crm.DateLayout)
	}
	return period
}

func crmAsOf(r *http.Request) string {
	if date := r.URL.Query().Get("as_of"); date != "" {
		return date
	}
	return time.Now().UTC().Format(crm.DateLayout)
}

func crmInt(raw string, defaultValue int64) (int64, error) {
	if raw == "" {
		return defaultValue, nil
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n <= 0 {
		return 0, db.ErrValidation
	}
	return n, nil
}

func (h crmHandler) summary(w http.ResponseWriter, r *http.Request, teacher int64) error {
	data, err := h.store.Summary(r.Context(), teacher, crmPeriod(r))
	if err == nil && r.URL.Query().Get("include") == "expense_categories" {
		data.CategorySuggestions, err = h.store.ExpenseCategoryNames(r.Context(), teacher)
	}
	if err == nil {
		sendJSON(w, 200, data)
	}
	return err
}

func (h crmHandler) settings(w http.ResponseWriter, r *http.Request, teacher int64) error {
	var input *crm.Settings
	if err := decodeCRM(w, r, &input); err != nil {
		return err
	}
	if input == nil {
		return db.ErrValidation
	}
	err := h.store.SaveSettings(r.Context(), teacher, *input)
	if err == nil {
		sendJSON(w, 200, input)
	}
	return err
}

func (h crmHandler) students(w http.ResponseWriter, r *http.Request, teacher int64) error {
	after, err := crmInt(r.URL.Query().Get("after"), 0)
	if err != nil {
		return err
	}
	limit, err := crmInt(r.URL.Query().Get("limit"), 50)
	if err != nil || limit > 100 {
		return db.ErrValidation
	}
	data, err := h.store.Students(r.Context(), teacher, after, int(limit), crmAsOf(r))
	if err == nil {
		sendJSON(w, 200, data)
	}
	return err
}

func (h crmHandler) student(w http.ResponseWriter, r *http.Request, teacher int64) error {
	id, err := crmInt(r.PathValue("id"), 0)
	if err != nil {
		return err
	}
	data, err := h.store.Student(r.Context(), teacher, id, crmAsOf(r))
	if err == nil {
		sendJSON(w, 200, data)
	}
	return err
}

func (h crmHandler) createStudent(w http.ResponseWriter, r *http.Request, teacher int64) error {
	var input crm.StudentInput
	if err := decodeCRM(w, r, &input); err != nil {
		return err
	}
	id, err := h.store.CreateStudent(r.Context(), teacher, input)
	if err == nil {
		sendJSON(w, 201, map[string]int64{"id": id})
	}
	return err
}

func (h crmHandler) updateStudent(w http.ResponseWriter, r *http.Request, teacher int64) error {
	id, err := crmInt(r.PathValue("id"), 0)
	if err != nil {
		return err
	}
	var input crm.StudentInput
	if err := decodeCRM(w, r, &input); err != nil {
		return err
	}
	err = h.store.UpdateStudent(r.Context(), teacher, id, input)
	if err == nil {
		sendJSON(w, 200, map[string]int64{"id": id})
	}
	return err
}

func (h crmHandler) entries(w http.ResponseWriter, r *http.Request, teacher int64) error {
	q := r.URL.Query()
	student, err := crmInt(q.Get("student"), 0)
	if err != nil {
		return err
	}
	limit, err := crmInt(q.Get("limit"), 50)
	if err != nil || limit > 100 {
		return db.ErrValidation
	}
	data, err := h.store.Entries(r.Context(), teacher, crmPeriod(r), q.Get("kind"), student, q.Get("before"), int(limit), q.Get("category"))
	if err == nil {
		sendJSON(w, 200, data)
	}
	return err
}

func (h crmHandler) entry(w http.ResponseWriter, r *http.Request, teacher int64) error {
	id, err := crmInt(r.PathValue("id"), 0)
	if err != nil {
		return err
	}
	data, err := h.store.Entry(r.Context(), teacher, id)
	if err == nil {
		sendJSON(w, 200, data)
	}
	return err
}

func (h crmHandler) createEntry(w http.ResponseWriter, r *http.Request, teacher int64) error {
	var input crm.EntryInput
	if err := decodeCRM(w, r, &input); err != nil {
		return err
	}
	data, err := h.store.CreateEntry(r.Context(), teacher, input)
	if err == nil {
		sendJSON(w, 201, data)
	}
	return err
}

func (h crmHandler) updateEntry(w http.ResponseWriter, r *http.Request, teacher int64) error {
	id, err := crmInt(r.PathValue("id"), 0)
	if err != nil {
		return err
	}
	var input crm.EntryInput
	if err := decodeCRM(w, r, &input); err != nil {
		return err
	}
	data, err := h.store.UpdateEntry(r.Context(), teacher, id, input)
	if err == nil {
		sendJSON(w, 200, data)
	}
	return err
}

func (h crmHandler) voidEntry(w http.ResponseWriter, r *http.Request, teacher int64) error {
	id, err := crmInt(r.PathValue("id"), 0)
	if err != nil {
		return err
	}
	revision, err := crmInt(r.URL.Query().Get("revision"), 0)
	if err != nil || revision < 1 || revision > 1<<31-1 {
		return db.ErrValidation
	}
	err = h.store.VoidEntry(r.Context(), teacher, id, int(revision))
	if err == nil {
		sendJSON(w, 200, map[string]bool{"ok": true})
	}
	return err
}
