package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
)

const googleCalendarAPI = "/api/v1/teacher/google-calendar"

var errGoogleBusy = errors.New("Выбранное время занято в Google Календаре.")

func (g *googleCalendar) register(mux *http.ServeMux) {
	for _, route := range []string{
		"GET " + googleCalendarAPI,
		"GET " + googleCalendarAPI + "/slots",
		"POST " + googleCalendarAPI + "/connect",
		"POST " + googleCalendarAPI + "/callback",
		"POST " + googleCalendarAPI + "/disconnect",
		"POST " + googleCalendarAPI + "/lessons/{id}/sync",
	} {
		mux.HandleFunc(route, g.handle)
	}
}

func googleCalendarError(w http.ResponseWriter, err error) {
	if code := googleProblemCode(err); code != "" {
		sendJSON(w, http.StatusServiceUnavailable, map[string]string{"error": err.Error(), "code": code})
		return
	}
	switch {
	case errors.Is(err, errGoogleBusy):
		sendJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	case errors.Is(err, errGoogleUnavailable):
		sendJSON(w, http.StatusServiceUnavailable, map[string]string{"error": errGoogleUnavailable.Error()})
	default:
		sendError(w, err)
	}
}

type googleLesson struct {
	ID         int64     `json:"id"`
	Title      string    `json:"title"`
	Start      time.Time `json:"start_at"`
	End        time.Time `json:"end_at"`
	SyncStatus string    `json:"sync_status"`
}

type googleCalendarView struct {
	Enabled             bool                  `json:"enabled"`
	Connected           bool                  `json:"connected"`
	Lessons             []googleLesson        `json:"lessons"`
	Windows             []db.CalendarInterval `json:"windows"`
	AvailabilityError   bool                  `json:"availability_error"`
	AvailabilityMessage string                `json:"availability_message,omitempty"`
}

func (g *googleCalendar) handle(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	user, err := currentUser(r, g.store, g.sessions)
	if err != nil {
		sendError(w, err)
		return
	}
	if user.Role != "teacher" {
		sendJSON(w, http.StatusForbidden, map[string]string{"error": "Недопустимая роль"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), googleFlowTimeout)
	defer cancel()
	if r.Pattern == "GET "+googleCalendarAPI+"/slots" {
		result, err := g.findSlots(ctx, user.ID, r.URL.Query())
		if err != nil {
			googleCalendarError(w, err)
			return
		}
		sendJSON(w, http.StatusOK, result)
		return
	}
	if r.Pattern == "POST "+googleCalendarAPI+"/disconnect" {
		if err := g.store.DisconnectGoogleCalendar(ctx, user.ID); err != nil {
			sendError(w, err)
			return
		}
		sendJSON(w, http.StatusOK, map[string]bool{"ok": true})
		return
	}
	if !g.enabled() {
		if r.Method == http.MethodGet {
			sendJSON(w, http.StatusOK, googleCalendarView{})
		} else {
			sendJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Подключение Google Календаря пока не настроено."})
		}
		return
	}
	if r.Pattern == "POST "+googleCalendarAPI+"/callback" {
		googleCalendarErrorIfNeeded(w, g.completeGoogleOAuth(w, r, ctx, user.ID))
		return
	}
	connection, err := g.store.GoogleCalendarConnection(ctx, user.ID)
	if err != nil && !errors.Is(err, db.ErrNotFound) {
		sendError(w, err)
		return
	}
	switch r.Pattern {
	case "GET " + googleCalendarAPI:
		view, err := g.view(ctx, user.ID, connection, r.URL.Query().Get("day"), r.URL.Query().Get("timezone"))
		if err != nil {
			googleCalendarError(w, err)
			return
		}
		sendJSON(w, http.StatusOK, view)
	case "POST " + googleCalendarAPI + "/connect":
		if connection.ID != "" {
			sendError(w, db.ErrConflict)
			return
		}
		startURL, err := g.beginGoogleOAuth(ctx, user.ID, r.Header.Get("Authorization"))
		if err != nil {
			googleCalendarError(w, err)
			return
		}
		sendJSON(w, http.StatusOK, map[string]string{"authorization_url": startURL})
	case "POST " + googleCalendarAPI + "/lessons/{id}/sync":
		id, ok := pathID(w, r, "id")
		if !ok {
			return
		}
		if connection.ID == "" {
			sendError(w, db.ErrConflict)
			return
		}
		if err := g.store.RequestGoogleCalendarExport(ctx, user.ID, id, connection.ID); err != nil {
			sendError(w, err)
			return
		}
		if err := g.sync(ctx, user.ID, id, connection, ""); err != nil {
			googleCalendarError(w, err)
			return
		}
		sendJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

func googleCalendarErrorIfNeeded(w http.ResponseWriter, err error) {
	if err != nil {
		googleCalendarError(w, err)
	}
}

func (g *googleCalendar) beginGoogleOAuth(ctx context.Context, teacher int64, session string) (string, error) {
	state, verifier := googleRandom(), googleRandom()
	stateHash := sha256.Sum256([]byte(state + "\x00" + session))
	challenge := sha256.Sum256([]byte(verifier))
	if err := g.store.BeginGoogleCalendarOAuth(ctx, teacher, stateHash[:], g.encrypt(teacher, verifier)); err != nil {
		return "", err
	}
	query := url.Values{"client_id": {g.clientID}, "redirect_uri": {g.redirectURL}, "response_type": {"code"},
		"scope": {googleCalendarScope}, "access_type": {"offline"}, "prompt": {"consent"}, "state": {state},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(challenge[:])}, "code_challenge_method": {"S256"}}
	return g.consentURL + "?" + query.Encode(), nil
}

func (g *googleCalendar) completeGoogleOAuth(w http.ResponseWriter, r *http.Request, ctx context.Context, teacher int64) error {
	var input struct {
		State string `json:"state"`
		Code  string `json:"code"`
	}
	if !readJSON(w, r, &input) {
		return nil
	}
	if len(input.State) != 43 || len(input.Code) > 2048 {
		return db.ErrValidation
	}
	digest := sha256.Sum256([]byte(input.State + "\x00" + r.Header.Get("Authorization")))
	stored, err := g.store.ClaimGoogleCalendarOAuth(ctx, teacher, digest[:])
	if errors.Is(err, db.ErrNotFound) {
		return db.ErrValidation
	}
	if err != nil {
		return err
	}
	if input.Code == "" {
		if err := g.store.FinishGoogleCalendarOAuth(ctx, teacher, digest[:], nil); err != nil {
			return err
		}
		sendJSON(w, http.StatusOK, map[string]bool{"connected": false})
		return nil
	}
	verifier, err := g.decrypt(teacher, stored)
	if err != nil {
		return err
	}
	token, err := g.token(ctx, url.Values{"grant_type": {"authorization_code"}, "code": {input.Code},
		"redirect_uri": {g.redirectURL}, "code_verifier": {verifier}})
	if err != nil {
		return err
	}
	if token.Refresh == "" || token.Scope != "" && !slices.Contains(strings.Fields(token.Scope), googleCalendarScope) {
		return errGoogleReconnect
	}
	if err := g.store.FinishGoogleCalendarOAuth(ctx, teacher, digest[:], g.encrypt(teacher, token.Refresh)); err != nil {
		return err
	}
	sendJSON(w, http.StatusOK, map[string]bool{"connected": true})
	return nil
}

func (g *googleCalendar) view(ctx context.Context, teacher int64, connection db.GoogleCalendarConnection, day, zone string) (googleCalendarView, error) {
	result := googleCalendarView{Enabled: true, Connected: connection.ID != "", Lessons: []googleLesson{}}
	if !result.Connected {
		return result, nil
	}
	loc, err := calendarLocation(zone)
	if err != nil {
		return result, err
	}
	selected, err := time.ParseInLocation(time.DateOnly, day, loc)
	if err != nil || selected.Year() < 1 || selected.Year() >= 9999 {
		return result, db.ErrValidation
	}
	lessons, err := g.store.ListTeacherLessons(ctx, teacher, selected, selected.AddDate(0, 0, 1))
	if err != nil {
		return result, err
	}
	for _, lesson := range lessons {
		revision, err := g.store.GoogleCalendarExportRevision(ctx, teacher, lesson.ID)
		if err != nil {
			return result, err
		}
		entry := googleLesson{ID: lesson.ID, Title: lesson.Title, Start: lesson.StartAt, End: lesson.EndAt, SyncStatus: "new"}
		if revision != nil {
			entry.SyncStatus = "pending"
			if *revision == lesson.Revision {
				entry.SyncStatus = "synced"
			}
		}
		result.Lessons = append(result.Lessons, entry)
	}
	// Local clock times, not elapsed hours since midnight (which differ on a DST transition).
	year, month, date := selected.Date()
	from := time.Date(year, month, date, 9, 0, 0, 0, loc)
	to := time.Date(year, month, date, 21, 0, 0, 0, loc)
	local, err := g.store.GoogleCalendarLocalBusy(ctx, teacher, from, to)
	if err != nil {
		return result, err
	}
	var remote []db.CalendarInterval
	access, err := g.access(ctx, teacher, connection.Credential)
	if err == nil {
		remote, err = g.busy(ctx, access, from, to, "")
	}
	if err != nil {
		result.AvailabilityError = true
		if googleProblemCode(err) != "" {
			result.AvailabilityMessage = err.Error()
		}
		return result, nil
	}
	result.Windows = freeGoogleWindows(from, to, append(local, remote...))
	return result, nil
}

func (g *googleCalendar) sync(ctx context.Context, teacher, lesson int64, connection db.GoogleCalendarConnection, access string) error {
	if access == "" {
		var err error
		access, err = g.access(ctx, teacher, connection.Credential)
		if err != nil {
			return err
		}
	}
	return g.store.SyncGoogleCalendarExport(ctx, teacher, lesson, connection.ID, func(latest db.Lesson) error {
		return g.upsert(ctx, access, teacher, latest)
	})
}

func (g *googleCalendar) checkLessonTime(ctx context.Context, teacher, lesson int64, input db.LessonInput) (db.GoogleCalendarConnection, string, bool, error) {
	var connection db.GoogleCalendarConnection
	if !g.enabled() {
		return connection, "", false, nil
	}
	connection, err := g.store.GoogleCalendarConnection(ctx, teacher)
	if errors.Is(err, db.ErrNotFound) {
		return connection, "", false, nil
	}
	if err != nil {
		return connection, "", false, err
	}
	exported, check := false, true
	if lesson != 0 {
		old, err := g.store.GetTeacherLesson(ctx, teacher, lesson)
		if err != nil {
			return connection, "", false, err
		}
		if input.ExpectedRevision != nil && *input.ExpectedRevision != old.Revision {
			return connection, "", false, db.ErrRevisionConflict
		}
		check = !input.StartAt.Equal(old.StartAt) || !input.EndAt.Equal(old.EndAt)
		revision, err := g.store.GoogleCalendarExportRevision(ctx, teacher, lesson)
		if err != nil {
			return connection, "", false, err
		}
		exported = revision != nil
	}
	if !check || input.StartAt.IsZero() || !input.StartAt.Before(input.EndAt) {
		return connection, "", exported, nil
	}
	access, err := g.access(ctx, teacher, connection.Credential)
	if err != nil {
		return connection, "", exported, err
	}
	exclude := ""
	if exported {
		exclude = g.eventID(teacher, lesson)
	}
	entries, err := g.busy(ctx, access, input.StartAt, input.EndAt, exclude)
	if err == nil && len(entries) != 0 {
		err = errGoogleBusy
	}
	return connection, access, exported, err
}
