package main

import (
	"net/http"
	"strings"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
)

func studentSettings(w http.ResponseWriter, r *http.Request, store *db.DB, sessions *sessions) {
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
	if r.Method == http.MethodDelete {
		if err := store.UnlinkTeacherStudent(r.Context(), user.ID, id); err != nil {
			sendError(w, err)
			return
		}
		sendJSON(w, http.StatusOK, map[string]bool{"unlinked": true})
		return
	}
	var card db.StudentCardSettings
	if r.Method == http.MethodPut {
		var patch db.StudentCardPatch
		if !readJSON(w, r, &patch) {
			return
		}
		card, err = store.UpdateStudentCard(r.Context(), user.ID, id, patch)
	} else {
		card, err = store.GetStudentCard(r.Context(), user.ID, id)
	}
	if err != nil {
		sendError(w, err)
		return
	}
	sendJSON(w, 200, card)
}

func studentCredentials(w http.ResponseWriter, r *http.Request, store *db.DB, sessions *sessions) {
	user, err := currentUser(r, store, sessions)
	if err != nil {
		sendError(w, err)
		return
	}
	if user.Role != "teacher" {
		sendJSON(w, 403, map[string]string{"error": "Требуется роль преподавателя"})
		return
	}
	var input struct {
		Name     string `json:"name"`
		Username string `json:"username"`
		Grade    *int16 `json:"grade"`
		Phone    string `json:"phone"`
		Telegram string `json:"telegram"`
		Program  string `json:"program"`
		Note     string `json:"note"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	random, err := newToken()
	if err != nil {
		sendError(w, err)
		return
	}
	if strings.TrimSpace(input.Username) == "" {
		input.Username = "student-" + random[20:36]
	}
	username, err := db.NormalizeUsername(input.Username)
	if err != nil {
		sendError(w, err)
		return
	}
	password := random[:20]
	hash, err := hashPassword(password)
	if err != nil {
		sendError(w, err)
		return
	}
	student, err := store.CreateTeacherStudent(r.Context(), user.ID, db.NewUser{
		Name: input.Name, Username: username, Email: username + "@local.test",
		Role: "student", Grade: input.Grade, PasswordHash: hash,
	}, db.StudentCardSettings{Phone: input.Phone, Telegram: input.Telegram, Program: input.Program, Note: input.Note})
	if err != nil {
		sendError(w, err)
		return
	}
	sendJSON(w, http.StatusCreated, map[string]any{"id": student.ID, "username": username, "password": password})
}

func teacherResources(w http.ResponseWriter, r *http.Request, store *db.DB, sessions *sessions) {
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
	var student, group *int64
	if strings.Contains(r.Pattern, "/groups/") {
		owned, err := store.GetGroup(r.Context(), id)
		if err != nil {
			sendError(w, err)
			return
		}
		if owned.TeacherID != user.ID {
			sendError(w, db.ErrNotFound)
			return
		}
		group = &id
	} else {
		if _, err := store.GetStudentCard(r.Context(), user.ID, id); err != nil {
			sendError(w, err)
			return
		}
		student = &id
	}
	var data any
	if strings.HasSuffix(r.Pattern, "/work") {
		data, err = store.ListGroupWork(r.Context(), user.ID, id)
	} else {
		data, err = store.ListTeacherBoardCards(r.Context(), user.ID, student, group)
	}
	if err != nil {
		sendError(w, err)
		return
	}
	sendJSON(w, 200, data)
}
