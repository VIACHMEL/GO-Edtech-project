package main

import (
	"bytes"
	"errors"
	"io"
	"mime"
	"net/http"
	"time"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
)

func workspaceItems(w http.ResponseWriter, r *http.Request, store *db.DB, sessions *sessions) {
	user, err := currentUser(r, store, sessions)
	if err != nil {
		sendError(w, err)
		return
	}
	if user.Role != "teacher" {
		sendJSON(w, 403, map[string]string{"error": "Требуется роль преподавателя"})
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
	var result any
	status := http.StatusOK
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		if id == 0 {
			before, limit, parseErr := pageParameters(r)
			if parseErr != nil {
				sendError(w, parseErr)
				return
			}
			result, err = store.ListWorkspaceItems(r.Context(), user.ID, before, limit)
		} else {
			result, err = store.GetWorkspaceItem(r.Context(), user.ID, id)
		}
	} else {
		var input db.WorkspaceInput
		if !readJSON(w, r, &input) {
			return
		}
		if id == 0 {
			result, err = store.CreateWorkspaceItem(r.Context(), user.ID, input)
			status = http.StatusCreated
		} else {
			result, err = store.UpdateWorkspaceItem(r.Context(), user.ID, id, input)
		}
	}
	if err != nil {
		sendError(w, err)
		return
	}
	sendJSON(w, status, result)
}

func workspaceUpload(w http.ResponseWriter, r *http.Request, store *db.DB, sessions *sessions) {
	user, err := currentUser(r, store, sessions)
	if err != nil {
		sendError(w, err)
		return
	}
	if user.Role != "teacher" {
		sendJSON(w, 403, map[string]string{"error": "Требуется роль преподавателя"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, db.WorkspaceFileLimit+64*1024)
	err = r.ParseMultipartForm(db.WorkspaceFileLimit + 64*1024)
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			sendJSON(w, 413, map[string]string{"error": "Файл должен быть не больше 5 МиБ"})
		} else {
			sendError(w, db.ErrValidation)
		}
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		sendError(w, db.ErrValidation)
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, db.WorkspaceFileLimit+1))
	if err != nil {
		sendError(w, err)
		return
	}
	item, err := store.CreateWorkspaceFile(r.Context(), user.ID, r.FormValue("title"), header.Filename, data)
	switch {
	case errors.Is(err, db.ErrWorkspaceFileSize):
		sendJSON(w, 413, map[string]string{"error": "Файл должен быть не больше 5 МиБ"})
	case errors.Is(err, db.ErrWorkspaceFileFormat):
		sendJSON(w, 415, map[string]string{"error": "Поддерживаются PDF, PNG и JPEG"})
	case err != nil:
		sendError(w, err)
	default:
		sendJSON(w, http.StatusCreated, item)
	}
}

func workspaceDownload(w http.ResponseWriter, r *http.Request, store *db.DB, sessions *sessions) {
	user, err := currentUser(r, store, sessions)
	if err != nil {
		sendError(w, err)
		return
	}
	if user.Role != "teacher" {
		sendJSON(w, 403, map[string]string{"error": "Требуется роль преподавателя"})
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	file, data, err := store.ReadWorkspaceFile(r.Context(), user.ID, id)
	if err != nil {
		sendError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Type", file.MIME)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": file.Name}))
	http.ServeContent(w, r, file.Name, time.Time{}, bytes.NewReader(data))
}
