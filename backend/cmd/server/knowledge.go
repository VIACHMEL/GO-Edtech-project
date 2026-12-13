package main

import (
	"errors"
	"net/http"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
)

func registerKnowledge(mux *http.ServeMux, store *db.DB, sessions *sessions) {
	for _, pattern := range []string{
		"GET /api/v1/teacher/knowledge/videos", "POST /api/v1/teacher/knowledge/videos",
		"GET /api/v1/teacher/knowledge/videos/{id}", "PUT /api/v1/teacher/knowledge/videos/{id}",
	} {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			knowledgeVideos(w, r, store, sessions, "teacher")
		})
	}
	mux.HandleFunc("GET /api/v1/student/knowledge/videos", func(w http.ResponseWriter, r *http.Request) {
		knowledgeVideos(w, r, store, sessions, "student")
	})
}

func knowledgeVideos(w http.ResponseWriter, r *http.Request, store *db.DB, sessions *sessions, role string) {
	user, err := currentUser(r, store, sessions)
	if err != nil {
		sendError(w, err)
		return
	}
	if user.Role != role {
		sendJSON(w, http.StatusForbidden, map[string]string{"error": "Раздел недоступен для этой роли"})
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
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		if id == 0 {
			before, limit, parseErr := pageParameters(r)
			if parseErr != nil {
				sendError(w, parseErr)
				return
			}
			result, err = store.ListKnowledgeVideos(r.Context(), user.ID, before, limit, role == "teacher")
		} else {
			result, err = store.GetKnowledgeVideo(r.Context(), user.ID, id)
		}
	case http.MethodPost, http.MethodPut:
		var input db.KnowledgeVideoInput
		if !readJSON(w, r, &input) {
			return
		}
		var savedID int64
		savedID, err = store.SaveKnowledgeVideo(r.Context(), user.ID, id, input)
		result = map[string]int64{"id": savedID}
		if r.Method == http.MethodPost {
			status = http.StatusCreated
		}
	}
	if errors.Is(err, db.ErrRevisionConflict) {
		sendJSON(w, http.StatusConflict, map[string]string{"error": "Видео уже изменили. Откройте свежую версию и повторите правки."})
		return
	}
	if errors.Is(err, db.ErrValidation) {
		sendJSON(w, http.StatusBadRequest, map[string]string{"error": "Проверьте название, HTTPS-ссылку и список действующих учеников."})
		return
	}
	if err != nil {
		sendError(w, err)
		return
	}
	sendJSON(w, status, result)
}
