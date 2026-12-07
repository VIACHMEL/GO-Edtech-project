package main

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"testing"
	"time"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
)

func TestGoogleCalendarFindsBusyIntervalsAndUpdatesTheSameEvent(t *testing.T) {
	from := time.Date(2026, 12, 4, 9, 0, 0, 0, lessonLocation)
	end := from.Add(3 * time.Hour)
	var inserted, patched int
	var saved googleEvent
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fake-access" {
			t.Error("missing synthetic access token")
		}
		switch r.Method {
		case http.MethodGet:
			if r.URL.Query().Get("singleEvents") != "true" || r.URL.Query().Get("timeMin") == "" {
				t.Error("missing interval or recurring event expansion")
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"timeZone": "Europe/Moscow", "items": []googleEvent{
				{ID: "private", Start: googleEventTime{DateTime: from.Add(time.Hour).Format(time.RFC3339)}, End: googleEventTime{DateTime: from.Add(2 * time.Hour).Format(time.RFC3339)}},
				{ID: "ignore", Start: googleEventTime{Date: "2026-12-04"}, End: googleEventTime{Date: "2026-12-05"}},
			}})
		case http.MethodPatch:
			if inserted == 0 {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			patched++
			if r.URL.Path != "/calendars/primary/events/"+saved.ID {
				t.Errorf("different event on move: %s", r.URL.Path)
			}
		case http.MethodPost:
			inserted++
			_ = json.NewDecoder(r.Body).Decode(&saved)
		}
	}))
	defer server.Close()
	client := &googleCalendar{apiURL: server.URL, client: server.Client(), eventKey: []byte("test key")}
	busy, err := client.busy(context.Background(), "fake-access", from, end, "ignore")
	if err != nil {
		t.Fatal(err)
	}
	windows := freeGoogleWindows(from, end, busy)
	if len(windows) != 2 || !windows[0].End.Equal(from.Add(time.Hour)) || !windows[1].Start.Equal(from.Add(2*time.Hour)) {
		t.Fatalf("incorrect free windows: %+v", windows)
	}
	lesson := db.Lesson{ID: 1, Title: "Математика", StartAt: from, EndAt: end}
	if err := client.upsert(context.Background(), "fake-access", 2, lesson); err != nil {
		t.Fatal(err)
	}
	lesson.StartAt, lesson.EndAt = from.Add(time.Hour), end.Add(time.Hour)
	if err := client.upsert(context.Background(), "fake-access", 2, lesson); err != nil {
		t.Fatal(err)
	}
	if inserted != 1 || patched != 1 || len(saved.ID) != 64 || !regexp.MustCompile(`^[0-9a-v]+$`).MatchString(saved.ID) {
		t.Fatalf("unstable or invalid event identity: %+v", saved)
	}
}

func TestGoogleCalendarTeacherConnectionAndLessonSyncHTTP(t *testing.T) {
	f := connectedFixture(t)
	t.Cleanup(func() {
		if _, err := f.store.Pool.Exec(context.Background(), "DELETE FROM lessons WHERE teacher_id=$1", f.teacher.ID); err != nil {
			t.Error(err)
		}
	})
	teacher, student, other := f.tokens[f.teacher.ID], f.tokens[f.student.ID], f.tokens[f.other.ID]
	from := time.Date(2030, 12, 4, 9, 0, 0, 0, lessonLocation)
	var exported googleEvent
	var inserts, patches, authorizations int
	var challenge string
	var exchangeStarted, exchangeRelease chan struct{}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			_ = r.ParseForm()
			switch r.Form.Get("grant_type") {
			case "authorization_code":
				authorizations++
				digest := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
				if r.Form.Get("code") != "fixture-code" || challenge != base64.RawURLEncoding.EncodeToString(digest[:]) {
					t.Error("invalid OAuth code verifier")
				}
				if exchangeStarted != nil {
					close(exchangeStarted)
					select {
					case <-exchangeRelease:
					case <-r.Context().Done():
						return
					}
				}
			case "refresh_token":
				if r.Form.Get("refresh_token") != "fixture-refresh" {
					t.Error("wrong refresh credential")
				}
			default:
				t.Error("unexpected OAuth grant")
			}
			_ = json.NewEncoder(w).Encode(googleToken{Access: "fixture-access", Refresh: "fixture-refresh", Scope: googleCalendarScope})
			return
		}
		if r.Header.Get("Authorization") != "Bearer fixture-access" {
			t.Error("unexpected provider access credential")
		}
		switch r.Method {
		case http.MethodGet:
			items := []googleEvent{{ID: "busy", Start: googleEventTime{DateTime: from.Add(time.Hour).Format(time.RFC3339)}, End: googleEventTime{DateTime: from.Add(2 * time.Hour).Format(time.RFC3339)}}}
			if exported.ID != "" {
				items = append(items, exported)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"timeZone": "Europe/Moscow", "items": items})
		case http.MethodPatch:
			if exported.ID == "" {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			id := exported.ID
			if r.URL.Path != primaryEvents+"/"+id {
				t.Errorf("the move used a different event: %s", r.URL.Path)
			}
			_ = json.NewDecoder(r.Body).Decode(&exported)
			exported.ID = id
			patches++
		case http.MethodPost:
			_ = json.NewDecoder(r.Body).Decode(&exported)
			inserts++
		}
	}))
	defer provider.Close()
	key := bytes.Repeat([]byte{7}, 32)
	block, _ := aes.NewCipher(key)
	secrets, _ := cipher.NewGCM(block)
	google := &googleCalendar{store: f.store, sessions: f.account.sessions, client: provider.Client(),
		secrets: secrets, eventKey: key, clientID: "fixture-client", clientSecret: "fixture-secret",
		redirectURL: "http://127.0.0.1:8080/teacher/calendar/google/callback/",
		consentURL:  "https://accounts.google.com/o/oauth2/v2/auth", tokenURL: provider.URL + "/token", apiURL: provider.URL}
	google.register(f.mux)
	for _, route := range []string{"POST /api/v1/teacher/lessons", "PUT /api/v1/teacher/lessons/{id}"} {
		f.mux.HandleFunc(route, func(w http.ResponseWriter, r *http.Request) { lessons(w, r, f.store, f.account.sessions, google, nil) })
	}
	path := "/teacher/google-calendar"
	f.json("POST", path+"/connect", student, nil, 403)
	var consent map[string]string
	decoded(t, f.json("POST", path+"/connect", teacher, nil, 200), &consent)
	consentURL, err := url.Parse(consent["authorization_url"])
	if err != nil {
		t.Fatal(err)
	}
	query := consentURL.Query()
	challenge = query.Get("code_challenge")
	code := map[string]string{"state": query.Get("state"), "code": "fixture-code"}
	f.json("POST", path+"/callback", other, code, 400)
	newSession, err := f.account.sessions.issue(f.teacher.ID, f.teacher.AuthVersion)
	if err != nil {
		t.Fatal(err)
	}
	f.json("POST", path+"/callback", newSession, code, 400)
	f.json("POST", path+"/callback", teacher, code, 200)
	f.json("POST", path+"/callback", teacher, code, 400)
	connection, err := f.store.GoogleCalendarConnection(context.Background(), f.teacher.ID)
	if err != nil || bytes.Contains(connection.Credential, []byte("fixture-refresh")) || authorizations != 1 {
		t.Fatalf("invalid credential persistence or duplicate OAuth exchange: %v", err)
	}
	input := db.LessonInput{Title: "Локальный урок Google", StudentID: &f.student.ID, StartAt: from, EndAt: from.Add(time.Hour)}
	var lesson db.Lesson
	decoded(t, f.json("POST", "/teacher/lessons", teacher, input, 201), &lesson)
	export := fmt.Sprintf("%s/lessons/%d/sync", path, lesson.ID)
	f.json("POST", export, teacher, nil, 200)
	input.ExpectedRevision = &lesson.Revision
	input.StartAt = from.Add(15 * time.Minute)
	f.json("PUT", fmt.Sprintf("/teacher/lessons/%d", lesson.ID), teacher, input, 200)
	if inserts != 1 || patches != 1 || exported.Start.DateTime != input.StartAt.UTC().Format(time.RFC3339) {
		t.Fatalf("move did not update existing event: inserts=%d patches=%d event=%+v", inserts, patches, exported)
	}
	input.ExpectedRevision = nil
	input.StartAt, input.EndAt = from.Add(time.Hour), from.Add(2*time.Hour)
	f.json("POST", "/teacher/lessons", teacher, input, 409)
	var status googleCalendarView
	decoded(t, f.json("GET", path+"?day=2030-12-04", teacher, nil, 200), &status)
	if !status.Connected || status.AvailabilityError || len(status.Windows) != 2 || len(status.Lessons) != 1 || status.Lessons[0].SyncStatus != "synced" {
		t.Fatalf("invalid integration page: %+v", status)
	}
	f.json("POST", path+"/disconnect", teacher, nil, 200)
	f.json("POST", "/teacher/lessons", teacher, input, 201)

	decoded(t, f.json("POST", path+"/connect", teacher, nil, 200), &consent)
	consentURL, err = url.Parse(consent["authorization_url"])
	if err != nil {
		t.Fatal(err)
	}
	query = consentURL.Query()
	challenge = query.Get("code_challenge")
	code["state"] = query.Get("state")
	body, _ := json.Marshal(code)
	request := httptest.NewRequest(http.MethodPost, "/api/v1"+path+"/callback", bytes.NewReader(body))
	request.Header.Set("Authorization", "Bearer "+teacher)
	exchangeStarted, exchangeRelease = make(chan struct{}), make(chan struct{})
	completed := make(chan int, 1)
	go func() {
		response := httptest.NewRecorder()
		f.mux.ServeHTTP(response, request)
		completed <- response.Code
	}()
	select {
	case <-exchangeStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("OAuth exchange did not start")
	}
	f.json("POST", path+"/disconnect", teacher, nil, 200)
	close(exchangeRelease)
	if code := <-completed; code != http.StatusConflict {
		t.Fatalf("delayed callback restored a disconnected account, status=%d", code)
	}
	decoded(t, f.json("GET", path+"?day=2030-12-04", teacher, nil, 200), &status)
	if status.Connected {
		t.Fatal("Google calendar reconnected after disconnect")
	}
}
