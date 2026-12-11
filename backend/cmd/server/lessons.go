package main

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
)

var lessonLocation, lessonLocationErr = time.LoadLocation("Europe/Moscow")

func lessonRoom(w http.ResponseWriter, r *http.Request, store *db.DB, sessions *sessions) {
	w.Header().Set("Cache-Control", "no-store")
	user, err := currentUser(r, store, sessions)
	if err != nil {
		sendError(w, err)
		return
	}
	role := "teacher"
	if strings.HasPrefix(r.URL.Path, "/api/v1/student/") {
		role = "student"
	}
	if user.Role != role {
		sendJSON(w, http.StatusForbidden, map[string]string{"error": "Недопустимая роль"})
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	switch r.Pattern {
	case "POST /api/v1/teacher/lessons/{id}/room/start":
		if err := store.StartLesson(r.Context(), user.ID, id); err != nil {
			sendError(w, err)
			return
		}
		sendJSON(w, 200, map[string]bool{"ok": true})
	case "POST /api/v1/teacher/lessons/{id}/room/preparation":
		var input struct {
			db.LessonActivityInput
			Remove int64 `json:"remove"`
		}
		if !readJSON(w, r, &input) {
			return
		}
		if err := store.PrepareLessonMaterial(r.Context(), user.ID, id, input.Remove, input.LessonActivityInput); err != nil {
			sendError(w, err)
			return
		}
		sendJSON(w, 200, map[string]bool{"ok": true})
	case "POST /api/v1/teacher/lessons/{id}/room/activities":
		var input db.LessonActivityInput
		if !readJSON(w, r, &input) {
			return
		}
		activity, err := store.AddLessonActivity(r.Context(), user.ID, id, input)
		if err != nil {
			sendError(w, err)
			return
		}
		sendJSON(w, 200, activity)
	default:
		room, err := store.GetLessonRoom(r.Context(), user.ID, id, role)
		if err != nil {
			sendError(w, err)
			return
		}
		sendJSON(w, 200, room)
	}
}

// Older clients omit the optional IANA zone and retain Moscow calendar dates.
func calendarLocation(name string) (*time.Location, error) {
	if name == "" {
		return lessonLocation, lessonLocationErr
	}
	if len(name) > 90 || name == "Local" {
		return nil, db.ErrValidation
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, db.ErrValidation
	}
	return loc, nil
}

func lessonDateRange(rawFrom, rawTo string, zones ...string) (time.Time, time.Time, error) {
	zone := ""
	if len(zones) > 0 {
		zone = zones[0]
	}
	loc, err := calendarLocation(zone)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	from, fromErr := time.ParseInLocation(time.DateOnly, rawFrom, loc)
	to, toErr := time.ParseInLocation(time.DateOnly, rawTo, loc)
	if fromErr != nil || toErr != nil || from.Year() < 1 || !from.Before(to) || to.After(from.AddDate(0, 0, 31)) {
		return time.Time{}, time.Time{}, db.ErrValidation
	}
	return from, to, nil
}

func lessons(w http.ResponseWriter, r *http.Request, store *db.DB, sessions *sessions, google *googleCalendar, account *accountAPI) {
	w.Header().Set("Cache-Control", "no-store")
	user, err := currentUser(r, store, sessions)
	if err != nil {
		sendError(w, err)
		return
	}
	role := "teacher"
	if strings.HasPrefix(r.URL.Path, "/api/v1/student/") {
		role = "student"
	}
	if user.Role != role {
		sendJSON(w, http.StatusForbidden, map[string]string{"error": "Недопустимая роль"})
		return
	}

	var id int64
	if r.PathValue("id") != "" {
		var ok bool
		id, ok = pathID(w, r, "id")
		if !ok {
			return
		}
	}
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		if id != 0 {
			lesson, err := store.GetTeacherLesson(r.Context(), user.ID, id)
			if err != nil {
				sendError(w, err)
				return
			}
			sendJSON(w, http.StatusOK, lesson)
			return
		}
		query := r.URL.Query()
		from, to, err := lessonDateRange(query.Get("from"), query.Get("to"), query.Get("timezone"))
		if err != nil {
			sendError(w, err)
			return
		}
		list := store.ListTeacherLessons
		if role == "student" {
			list = store.ListStudentLessons
		}
		entries, err := list(r.Context(), user.ID, from, to)
		if err != nil {
			sendError(w, err)
			return
		}
		sendJSON(w, http.StatusOK, entries)
		return
	}

	var input db.LessonInput
	if !readJSON(w, r, &input) {
		return
	}
	notify := account != nil && account.telegram != nil
	if notify && id != 0 {
		previous, err := store.GetTeacherLesson(r.Context(), user.ID, id)
		notify = err == nil && (!previous.StartAt.Equal(input.StartAt) || !previous.EndAt.Equal(input.EndAt))
	}
	googleCtx, cancelGoogle := context.WithTimeout(r.Context(), googleFlowTimeout)
	defer cancelGoogle()
	connection, googleAccess, exported, err := google.checkLessonTime(googleCtx, user.ID, id, input)
	if errors.Is(err, db.ErrRevisionConflict) {
		sendJSON(w, http.StatusConflict, map[string]string{"error": "Занятие уже изменено. Откройте актуальную версию."})
		return
	}
	if err != nil {
		googleCalendarError(w, err)
		return
	}
	var saved db.Lesson
	status := http.StatusCreated
	if id == 0 {
		saved, err = store.CreateLesson(r.Context(), user.ID, input)
	} else {
		saved, err = store.UpdateLesson(r.Context(), user.ID, id, input)
		status = http.StatusOK
	}
	if errors.Is(err, db.ErrRevisionConflict) {
		sendJSON(w, http.StatusConflict, map[string]string{"error": "Занятие уже изменено. Откройте актуальную версию."})
		return
	}
	if err != nil {
		sendError(w, err)
		return
	}
	if notify && saved.StartAt.After(time.Now()) {
		account.notifyLesson(user.ID, saved, id != 0)
	}
	pending := false
	if connection.ID != "" && id != 0 {
		if !exported {
			// A first export may have been requested while the edited lesson was being saved.
			revision, err := store.GoogleCalendarExportRevision(r.Context(), user.ID, saved.ID)
			exported, pending = revision != nil, err != nil
		}
		if exported {
			pending = google.sync(googleCtx, user.ID, saved.ID, connection, googleAccess) != nil
		}
	}
	sendJSON(w, status, struct {
		db.Lesson
		GooglePending bool `json:"google_sync_pending,omitempty"`
	}{saved, pending})
}
