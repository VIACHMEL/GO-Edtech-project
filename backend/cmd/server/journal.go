package main

import (
	"bytes"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
)

func registerJournal(mux *http.ServeMux, store *db.DB, sessions *sessions) {
	for _, pattern := range []string{
		"GET /api/v1/teacher/journal",
		"GET /api/v1/teacher/journal/{student}",
		"PUT /api/v1/teacher/journal/{student}",
		"PUT /api/v1/teacher/journal/{student}/lessons/{lesson}",
		"PATCH /api/v1/teacher/journal/{student}/lessons",
		"GET /api/v1/teacher/journal/{student}/cover",
		"POST /api/v1/teacher/journal/{student}/cover",
		"DELETE /api/v1/teacher/journal/{student}/cover",
		"POST /api/v1/teacher/journal/{student}/lessons/{lesson}/materials",
		"PUT /api/v1/teacher/journal/{student}/lessons/{lesson}/materials/{material}",
		"GET /api/v1/student/journal",
		"GET /api/v1/journal/materials/{material}",
	} {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) { serveJournal(w, r, store, sessions) })
	}
}

func serveJournal(w http.ResponseWriter, r *http.Request, store *db.DB, sessions *sessions) {
	w.Header().Set("Cache-Control", "no-store")
	ctx := r.Context()
	if r.Pattern == "GET /api/v1/journal/materials/{material}" {
		actor, authenticated := boardActor(store, sessions)(r)
		if !authenticated {
			sendError(w, errUnauthorized)
			return
		}
		id, ok := pathID(w, r, "material")
		if !ok {
			return
		}
		file, data, err := store.ReadJournalMaterial(ctx, actor, id)
		if err != nil {
			sendError(w, err)
			return
		}
		w.Header().Set("Content-Type", file.MIME)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": file.Name}))
		http.ServeContent(w, r, file.Name, time.Time{}, bytes.NewReader(data))
		return
	}
	if r.Pattern == "GET /api/v1/teacher/journal/{student}/cover" {
		actor, authenticated := boardActor(store, sessions)(r)
		if !authenticated {
			sendError(w, errUnauthorized)
			return
		}
		student, ok := pathID(w, r, "student")
		if !ok {
			return
		}
		mediaType, data, err := store.ReadJournalCover(ctx, actor, student)
		if err != nil {
			sendError(w, err)
			return
		}
		w.Header().Set("Content-Type", mediaType)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		http.ServeContent(w, r, "journal-cover", time.Time{}, bytes.NewReader(data))
		return
	}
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
	if r.Pattern == "GET /api/v1/teacher/journal" {
		students, err := store.ListJournalStudents(ctx, user.ID)
		if err != nil {
			sendError(w, err)
			return
		}
		sendJSON(w, http.StatusOK, map[string]any{"students": students})
		return
	}
	student := user.ID
	if role == "teacher" {
		var ok bool
		student, ok = pathID(w, r, "student")
		if !ok {
			return
		}
	}
	if r.Method == http.MethodGet {
		var cursor int64
		if raw := r.URL.Query().Get("cursor"); raw != "" {
			cursor, err = strconv.ParseInt(raw, 10, 64)
			if err != nil || cursor <= 0 {
				sendError(w, db.ErrValidation)
				return
			}
		}
		view, err := store.GetJournal(ctx, user.ID, student, role, cursor, r.URL.Query().Get("materials") == "1")
		if err != nil {
			sendError(w, err)
			return
		}
		sendJSON(w, http.StatusOK, view)
		return
	}
	if r.Pattern == "PUT /api/v1/teacher/journal/{student}" {
		var input db.JournalProfileInput
		if !readJSON(w, r, &input) {
			return
		}
		journalMutation(w, store.UpdateJournalProfile(ctx, user.ID, student, input))
		return
	}
	switch r.Pattern {
	case "PATCH /api/v1/teacher/journal/{student}/lessons":
		var input db.JournalLessonPatch
		if readJSON(w, r, &input) {
			journalMutation(w, store.PatchJournalLessons(ctx, user.ID, student, input))
		}
		return
	case "POST /api/v1/teacher/journal/{student}/cover":
		journalUploadCover(w, r, store, user.ID, student)
		return
	case "DELETE /api/v1/teacher/journal/{student}/cover":
		journalMutation(w, store.ResetJournalCover(ctx, user.ID, student))
		return
	}
	lesson, ok := pathID(w, r, "lesson")
	if !ok {
		return
	}
	switch r.Pattern {
	case "PUT /api/v1/teacher/journal/{student}/lessons/{lesson}":
		var input db.JournalLessonInput
		if !readJSON(w, r, &input) {
			return
		}
		journalMutation(w, store.UpdateJournalLesson(ctx, user.ID, student, lesson, input))
	case "POST /api/v1/teacher/journal/{student}/lessons/{lesson}/materials":
		journalUpload(w, r, store, user.ID, student, lesson)
	case "PUT /api/v1/teacher/journal/{student}/lessons/{lesson}/materials/{material}":
		id, ok := pathID(w, r, "material")
		if !ok {
			return
		}
		var input struct {
			Shared *bool `json:"shared"`
		}
		if !readJSON(w, r, &input) {
			return
		}
		if input.Shared == nil {
			sendError(w, db.ErrValidation)
			return
		}
		journalMutation(w, store.ShareJournalMaterial(ctx, user.ID, student, lesson, id, *input.Shared))
	}
}

func journalUploadCover(w http.ResponseWriter, r *http.Request, store *db.DB, teacher, student int64) {
	name, err := url.PathUnescape(r.Header.Get("X-Journal-Filename"))
	if err != nil || name == "" {
		sendError(w, db.ErrValidation)
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, db.JournalCoverLimit))
	if err == nil {
		err = store.SetJournalCover(r.Context(), teacher, student, name, data)
	}
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge), errors.Is(err, db.ErrWorkspaceFileSize):
		sendJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "Обложка должна быть не больше 5 МиБ"})
	case errors.Is(err, db.ErrWorkspaceFileFormat):
		sendJSON(w, http.StatusUnsupportedMediaType, map[string]string{"error": "Для обложки выберите PNG или JPEG"})
	default:
		journalMutation(w, err)
	}
}

func journalMutation(w http.ResponseWriter, err error) {
	if err != nil {
		sendError(w, err)
		return
	}
	sendJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func journalUpload(w http.ResponseWriter, r *http.Request, store *db.DB, teacher, student, lesson int64) {
	name, err := url.PathUnescape(r.Header.Get("X-Journal-Filename"))
	shared := r.URL.Query().Get("shared")
	if err != nil || name == "" || (shared != "" && shared != "1") {
		sendError(w, db.ErrValidation)
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, db.JournalFileLimit))
	if err == nil {
		var material db.JournalMaterial
		material, err = store.AddJournalMaterial(r.Context(), teacher, student, lesson, name, data, shared == "1")
		if err == nil {
			sendJSON(w, http.StatusCreated, material)
			return
		}
	}
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge), errors.Is(err, db.ErrWorkspaceFileSize):
		sendJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "Файл должен быть не больше 10 МиБ"})
	case errors.Is(err, db.ErrWorkspaceFileFormat):
		sendJSON(w, http.StatusUnsupportedMediaType, map[string]string{"error": "Поддерживаются PDF, PNG, JPEG и PPTX"})
	default:
		sendError(w, err)
	}
}
