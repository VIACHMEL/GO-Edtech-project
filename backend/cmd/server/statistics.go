package main

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
)

func resultSummary(w http.ResponseWriter, r *http.Request, store *db.DB, sessions *sessions) {
	user, err := currentUser(r, store, sessions)
	if err != nil {
		sendError(w, err)
		return
	}
	query := r.URL.Query()
	zone := query.Get("tz")
	if zone == "" {
		zone = "Europe/Moscow"
	}
	if len(zone) > 90 || zone == "Local" || strings.HasPrefix(zone, "posix/") || strings.HasPrefix(zone, "right/") {
		sendError(w, db.ErrValidation)
		return
	}
	if _, err := time.LoadLocation(zone); err != nil {
		sendError(w, db.ErrValidation)
		return
	}
	options := db.ResultSummaryOptions{Limit: db.DefaultResultHistoryLimit, Zone: zone}
	for _, key := range []string{"from", "to"} {
		if raw := query.Get(key); raw != "" {
			day, err := time.Parse(time.DateOnly, raw)
			if err != nil || day.Year() < 1 {
				sendError(w, db.ErrValidation)
				return
			}
			if key == "from" {
				options.From = &day
			} else {
				options.To = &day
			}
		}
	}
	if options.From != nil && options.To != nil && options.From.After(*options.To) {
		sendError(w, db.ErrValidation)
		return
	}
	if r.URL.Path == "/api/v1/student/comments" {
		if user.Role != "student" {
			sendJSON(w, http.StatusForbidden, map[string]string{"error": "Требуется роль ученика"})
			return
		}
		if raw := query.Get("before_id"); raw != "" {
			options.BeforeID, err = strconv.ParseInt(raw, 10, 64)
			if err != nil || options.BeforeID <= 0 {
				sendError(w, db.ErrValidation)
				return
			}
		}
		comments, err := store.PublishedComments(r.Context(), user.ID, options)
		if err != nil {
			sendError(w, err)
			return
		}
		sendJSON(w, http.StatusOK, comments)
		return
	}
	if raw := query.Get("student_id"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 || user.Role != "teacher" {
			sendError(w, db.ErrValidation)
			return
		}
		options.StudentID = &id
	}
	if raw := query.Get("limit"); raw != "" {
		options.Limit, err = strconv.Atoi(raw)
		if err != nil || options.Limit < 1 || options.Limit > db.MaxResultHistoryLimit {
			sendError(w, db.ErrValidation)
			return
		}
	}
	if raw := query.Get("cursor"); raw != "" {
		data, decodeErr := base64.RawURLEncoding.DecodeString(raw)
		stamp, id, found := strings.Cut(string(data), "|")
		before, timeErr := time.Parse(time.RFC3339Nano, stamp)
		options.BeforeID, err = strconv.ParseInt(id, 10, 64)
		if len(raw) > 128 || decodeErr != nil || !found || timeErr != nil || err != nil || options.BeforeID <= 0 {
			sendError(w, db.ErrValidation)
			return
		}
		options.Before = &before
	}
	result, err := store.GetResultSummary(r.Context(), user.ID, user.Role, options)
	if err != nil {
		sendError(w, err)
		return
	}
	if len(result.History) > options.Limit {
		result.History = result.History[:options.Limit]
		last := result.History[len(result.History)-1]
		cursor := fmt.Sprintf("%s|%d", last.SubmittedAt.UTC().Format(time.RFC3339Nano), last.ID)
		result.NextCursor = base64.RawURLEncoding.EncodeToString([]byte(cursor))
	}
	sendJSON(w, http.StatusOK, result)
}
