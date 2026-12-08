package main

import (
	"net/http"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/carddata"
	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
)

const (
	routeCardGet       = "GET /api/v1/teacher/card"
	routeCardSave      = "PUT /api/v1/teacher/card"
	routeCardPublish   = "POST /api/v1/teacher/card/publish"
	routeCardUnpublish = "POST /api/v1/teacher/card/unpublish"
	routeCardDelete    = "DELETE /api/v1/teacher/card"
	routeCardPublic    = "GET /api/v1/public/cards/{slug}"
)

const teacherRole = "teacher"

type cardAPI struct {
	store    *db.DB
	sessions *sessions
}

func newCardAPI(store *db.DB, sessionStore *sessions) *cardAPI {
	return &cardAPI{store: store, sessions: sessionStore}
}

func (a *cardAPI) register(mux *http.ServeMux) {
	mux.HandleFunc(routeCardGet, a.getMyCard)
	mux.HandleFunc(routeCardSave, a.saveDraft)
	mux.HandleFunc(routeCardPublish, a.publish)
	mux.HandleFunc(routeCardUnpublish, a.unpublish)
	mux.HandleFunc(routeCardDelete, a.deleteCard)
	mux.HandleFunc(routeCardPublic, a.getPublicCard)
}

func (a *cardAPI) getMyCard(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requireTeacher(w, r)
	if !ok {
		return
	}
	card, err := carddata.NewService(a.store).GetMyCard(r.Context(), user.ID)
	if err != nil {
		sendError(w, err)
		return
	}
	sendJSON(w, http.StatusOK, card)
}

func (a *cardAPI) saveDraft(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requireTeacher(w, r)
	if !ok {
		return
	}
	var req carddata.SaveCardRequest
	if !readJSON(w, r, &req) {
		return
	}
	card, err := carddata.NewService(a.store).SaveDraft(r.Context(), user.ID, req)
	if err != nil {
		sendError(w, err)
		return
	}
	sendJSON(w, http.StatusOK, card)
}

func (a *cardAPI) publish(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requireTeacher(w, r)
	if !ok {
		return
	}
	card, err := carddata.NewService(a.store).Publish(r.Context(), user)
	if err != nil {
		sendError(w, err)
		return
	}
	sendJSON(w, http.StatusOK, card)
}

func (a *cardAPI) unpublish(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requireTeacher(w, r)
	if !ok {
		return
	}
	card, err := carddata.NewService(a.store).Unpublish(r.Context(), user.ID)
	if err != nil {
		sendError(w, err)
		return
	}
	sendJSON(w, http.StatusOK, card)
}

func (a *cardAPI) deleteCard(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requireTeacher(w, r)
	if !ok {
		return
	}
	if err := carddata.NewService(a.store).Delete(r.Context(), user.ID); err != nil {
		sendError(w, err)
		return
	}
	sendJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *cardAPI) getPublicCard(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	if slug == "" {
		sendError(w, db.ErrValidation)
		return
	}
	card, err := carddata.NewService(a.store).GetPublic(r.Context(), slug)
	if err != nil {
		sendError(w, err)
		return
	}
	sendJSON(w, http.StatusOK, card)
}

func (a *cardAPI) requireTeacher(w http.ResponseWriter, r *http.Request) (*db.User, bool) {
	user, err := currentUser(r, a.store, a.sessions)
	if err != nil {
		sendError(w, err)
		return nil, false
	}
	if user.Role != teacherRole {
		sendJSON(w, http.StatusForbidden, map[string]string{"error": "Требуется роль преподавателя"})
		return nil, false
	}
	return user, true
}