package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
)

func TestTelegramLargeUpdateBatchStillDeliversLogin(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		batch := make([]telegramUpdate, 8)
		for i := range batch {
			batch[i] = telegramUpdate{ID: int64(i + 1), Message: &telegramMessage{Text: strings.Repeat("🎓", 3000)}}
		}
		batch[7].Message.Text = "/start signin_ticket"
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": batch})
	}))
	defer server.Close()
	client := &telegramClient{baseURL: server.URL, client: server.Client()}
	var updates []telegramUpdate
	if err := client.call(context.Background(), "getUpdates", map[string]int{"limit": 8}, &updates); err != nil ||
		len(updates) != 8 || updates[7].Message.Text != "/start signin_ticket" {
		t.Fatalf("login behind large messages not received: %v", err)
	}
}

func TestTelegramBindingRemindersAndSessionRevocationHTTP(t *testing.T) {
	f := connectedFixture(t)
	var failing atomic.Bool
	var uncertain atomic.Bool
	var requests atomic.Int32
	messages := make(chan struct {
		Chat int64
		Text string
	}, 4)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.URL.Path != "/bot-test/sendMessage" {
			t.Error("unexpected Telegram method", r.URL.Path)
		}
		if failing.Load() {
			w.WriteHeader(503)
			w.Write([]byte(`{"ok":false,"description":"private server error"}`))
			return
		}
		var message struct {
			Chat int64  `json:"chat_id"`
			Text string `json:"text"`
		}
		if err := json.NewDecoder(r.Body).Decode(&message); err != nil {
			t.Error(err)
		}
		messages <- struct {
			Chat int64
			Text string
		}{message.Chat, message.Text}
		if uncertain.Load() {
			w.Write([]byte(`{"unexpected":true}`))
			return
		}
		w.Write([]byte(`{"ok":true,"result":{"message_id":1}}`))
	}))
	defer server.Close()
	f.account.telegram = &telegramClient{token: "local-test-bot-token", username: "fixture_bot", baseURL: server.URL + "/bot-test", client: server.Client()}
	student, teacher, other := f.tokens[f.student.ID], f.tokens[f.teacher.ID], f.tokens[f.other.ID]
	chatID := f.student.ID * 10000
	f.json("POST", "/auth/telegram", "", nil, 404)
	f.json("POST", "/me/telegram", "", nil, 401)
	connect := func(token, chatType string) (bool, error) {
		var link struct{ URL string }
		decoded(t, f.json("POST", "/me/telegram", token, nil, 200), &link)
		parsed, err := url.Parse(link.URL)
		if err != nil || parsed.Host != "t.me" || parsed.Path != "/fixture_bot" {
			t.Fatalf("unexpected Telegram URL: %q, %v", link.URL, err)
		}
		var update telegramUpdate
		if err := json.Unmarshal([]byte(fmt.Sprintf(`{"message":{"text":"/start %s","chat":{"id":%d,"type":%q},"from":{"id":%d}}}`,
			parsed.Query().Get("start"), chatID, chatType, chatID)), &update); err != nil {
			t.Fatal(err)
		}
		linked, err := f.account.consumeTelegramUpdate(context.Background(), update, time.Now())
		if linked {
			if again, err := f.account.consumeTelegramUpdate(context.Background(), update, time.Now()); again || err != nil {
				t.Fatalf("Telegram link was reusable: %v, %v", again, err)
			}
		}
		return linked, err
	}
	if linked, err := connect(student, "group"); linked || err != nil {
		t.Fatalf("telegram link unexpectedly accepted from a group: %v, %v", linked, err)
	}
	if linked, err := connect(student, "private"); !linked || err != nil {
		t.Fatalf("telegram private link failed: %v, %v", linked, err)
	}
	if linked, err := connect(other, "private"); linked || err == nil {
		t.Fatalf("same Telegram chat was linked twice: %v, %v", linked, err)
	}
	f.json("PATCH", "/me/account", student, map[string]any{"telegram_reminders": true}, 200)
	worksheet := f.worksheet()
	assignment := f.assignment(worksheet)
	path := fmt.Sprintf("/assignments/%d/remind", assignment.ID)
	f.json("POST", path, other, nil, 404)
	f.json("POST", path, student, nil, 403)
	operation := map[string]string{"operation_id": "6383d3f0-7783-4806-a4b3-e7d9d4c75318"}
	f.json("POST", path, teacher, operation, 200)
	select {
	case message := <-messages:
		if message.Chat != chatID || !strings.Contains(message.Text, worksheet.Title) {
			t.Fatal("incorrect Telegram recipient or message")
		}
	case <-time.After(time.Second):
		t.Fatal("Telegram did not receive the reminder")
	}
	f.json("POST", path, teacher, nil, 429)
	// Start a fresh integration handler with no in-memory state.
	restarted := &accountAPI{store: f.store, sessions: f.account.sessions, telegram: f.account.telegram}
	f.mux = http.NewServeMux()
	restarted.register(f.mux)
	f.json("POST", path, teacher, operation, 200)
	f.json("POST", path, teacher, nil, 429)
	if got := requests.Load(); got != 1 {
		t.Fatalf("repeated reminder reached Telegram: got %d Bot API requests, want 1", got)
	}
	if _, err := f.store.Pool.Exec(context.Background(), `UPDATE reminder_operations SET created_at=now()-interval '2 minutes' WHERE assignment_id=$1`, assignment.ID); err != nil {
		t.Fatal(err)
	}
	f.json("POST", path, teacher, operation, 200)
	newOperation := map[string]string{"operation_id": "6383d3f0-7783-4806-a4b3-e7d9d4c75319"}
	f.json("POST", path, teacher, newOperation, 200)
	<-messages
	second := f.assignment(worksheet)
	secondPath := fmt.Sprintf("/assignments/%d/remind", second.ID)
	failing.Store(true)
	response := f.json("POST", secondPath, teacher, nil, 503)
	if strings.Contains(response.Body.String(), "local-test-bot-token") || strings.Contains(response.Body.String(), "private server error") {
		t.Fatal("external error leaked")
	}
	failing.Store(false)
	f.json("POST", secondPath, teacher, nil, 200)
	<-messages
	uncertain.Store(true)
	unknown := f.assignment(worksheet)
	unknownPath := fmt.Sprintf("/assignments/%d/remind", unknown.ID)
	f.json("POST", unknownPath, teacher, operation, 503)
	<-messages
	uncertain.Store(false)
	f.json("POST", unknownPath, teacher, operation, 409)
	f.json("PATCH", "/me/account", student, map[string]any{"telegram_reminders": false}, 200)
	third := f.assignment(worksheet)
	f.json("POST", fmt.Sprintf("/assignments/%d/remind", third.ID), teacher, nil, 409)
	if got := requests.Load(); got != 5 {
		t.Fatalf("unexpected Bot API calls after an uncertain delivery retry or missing consent: got %d, want 5", got)
	}
	start := time.Now().Add(48 * time.Hour)
	studentID := f.student.ID
	lesson, err := f.store.CreateLesson(context.Background(), f.teacher.ID, db.LessonInput{
		Title: "Telegram lesson", StudentID: &studentID, StartAt: start, EndAt: start.Add(time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := f.store.Pool.Exec(context.Background(), "DELETE FROM lessons WHERE id=$1", lesson.ID); err != nil {
			t.Error(err)
		}
	})
	recipients, err := f.store.LessonTelegramRecipients(context.Background(), f.teacher.ID, lesson.ID, lesson.Revision, time.Now())
	if len(recipients) != 0 || err != nil {
		t.Fatalf("received lesson recipients without consent: %v, %v", recipients, err)
	}
	f.json("PATCH", "/me/account", student, map[string]any{"telegram_reminders": true}, 200)
	f.account.lessonNotificationSlots = make(chan struct{}, 1)
	f.account.notifyLesson(f.teacher.ID, lesson, false)
	select {
	case message := <-messages:
		if message.Chat != chatID || !strings.Contains(message.Text, lesson.Title) {
			t.Fatal("incorrect Telegram lesson recipient or message")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Telegram did not receive the lesson notification")
	}
	var unlinked struct {
		Token          string
		TelegramLinked bool `json:"telegram_linked"`
	}
	decoded(t, f.json("DELETE", "/me/telegram", student, nil, 200), &unlinked)
	if unlinked.Token == "" || unlinked.TelegramLinked {
		t.Fatal("unlink did not rotate the session")
	}
	f.json("GET", "/me/account", student, nil, 401)
	f.json("GET", "/me/account", unlinked.Token, nil, 200)
}

func mailFinished(t *testing.T, a *accountAPI) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for len(a.mailSlots) > 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if len(a.mailSlots) > 0 {
		t.Fatal("mail worker did not finish")
	}
}

func TestPasswordRecoveryDeliveryExpiryAndSingleUseHTTP(t *testing.T) {
	f := connectedFixture(t)
	server := testSMTP(t, "starttls")
	f.account.mail = server.mailer
	ctx := context.Background()
	_, err := f.store.Pool.Exec(ctx, "UPDATE users SET telegram_id=$2,telegram_username='fixture',telegram_reminders=true WHERE id=$1", f.teacher.ID, f.teacher.ID*10000)
	if err != nil {
		t.Fatal(err)
	}
	request := func(email string) *httptest.ResponseRecorder {
		return f.json("POST", "/auth/password/reset/request", "", map[string]any{"email": email}, 202)
	}
	known := request(f.teacher.Email)
	unknown := request("unknown@example.invalid")
	local := request("student@local.test")
	if known.Body.String() != unknown.Body.String() || known.Body.String() != local.Body.String() {
		t.Fatal("account existence disclosed")
	}
	mailFinished(t, f.account)
	var message string
	select {
	case message = <-server.messages:
	case <-time.After(time.Second):
		t.Fatal("no recovery email")
	}
	if len(server.messages) != 0 || !strings.Contains(message, "To: "+f.teacher.Email) {
		t.Fatal("email sent to an unexpected account")
	}
	tokenPattern := regexp.MustCompile(`token=([a-f0-9]{64})`)
	match := tokenPattern.FindStringSubmatch(message)
	if len(match) != 2 {
		t.Fatal("no recovery token in email")
	}
	token := match[1]
	var storedHash string
	if err := f.store.Pool.QueryRow(ctx, "SELECT password_reset_hash FROM users WHERE id=$1", f.teacher.ID).Scan(&storedHash); err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256([]byte(token))
	if storedHash == token || storedHash != hex.EncodeToString(hash[:]) {
		t.Fatal("reset token was not hashed")
	}
	f.json("POST", "/auth/password/reset/confirm", "", map[string]any{"token": token, "password": "recovered-password"}, 200)
	f.json("POST", "/auth/password/reset/confirm", "", map[string]any{"token": token, "password": "another-password"}, 400)
	f.json("GET", "/me/account", f.tokens[f.teacher.ID], nil, 401)
	var login struct{ Token string }
	decoded(t, f.json("POST", "/login", "", map[string]any{"email": f.teacher.Email, "password": "recovered-password"}, 200), &login)
	var settings map[string]any
	decoded(t, f.json("GET", "/me/account", login.Token, nil, 200), &settings)
	if settings["telegram_linked"] != false || settings["telegram_reminders"] != false {
		t.Fatal("recovery kept Telegram access")
	}
	_, err = f.store.Pool.Exec(ctx, "UPDATE users SET password_reset_requested_at=NOW()-INTERVAL '2 minutes' WHERE id=$1", f.teacher.ID)
	if err != nil {
		t.Fatal(err)
	}
	request(f.teacher.Email)
	mailFinished(t, f.account)
	message = <-server.messages
	token = tokenPattern.FindStringSubmatch(message)[1]

	// An unsuccessful resend must leave both the old hash and expiry untouched.
	var previousHash string
	var previousExpiry time.Time
	if err := f.store.Pool.QueryRow(ctx, "SELECT password_reset_hash,password_reset_expires_at FROM users WHERE id=$1", f.teacher.ID).Scan(&previousHash, &previousExpiry); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.Pool.Exec(ctx, "UPDATE users SET password_reset_requested_at=NOW()-INTERVAL '2 minutes' WHERE id=$1", f.teacher.ID); err != nil {
		t.Fatal(err)
	}
	server.fail.Store(true)
	request(f.teacher.Email)
	mailFinished(t, f.account)
	var keptHash string
	var keptExpiry time.Time
	if err := f.store.Pool.QueryRow(ctx, "SELECT password_reset_hash,password_reset_expires_at FROM users WHERE id=$1", f.teacher.ID).Scan(&keptHash, &keptExpiry); err != nil {
		t.Fatal(err)
	}
	if keptHash != previousHash || !keptExpiry.Equal(previousExpiry) {
		t.Fatal("failed resend replaced the previous link")
	}
	f.json("POST", "/auth/password/reset/confirm", "", map[string]any{"token": token, "password": "previous-link-still-works"}, 200)

	server.fail.Store(false)
	if _, err := f.store.Pool.Exec(ctx, "UPDATE users SET password_reset_requested_at=NOW()-INTERVAL '2 minutes' WHERE id=$1", f.teacher.ID); err != nil {
		t.Fatal(err)
	}
	request(f.teacher.Email)
	mailFinished(t, f.account)
	token = tokenPattern.FindStringSubmatch(<-server.messages)[1]
	if _, err := f.store.Pool.Exec(ctx, "UPDATE users SET password_reset_expires_at=NOW()-INTERVAL '1 minute' WHERE id=$1", f.teacher.ID); err != nil {
		t.Fatal(err)
	}
	f.json("POST", "/auth/password/reset/confirm", "", map[string]any{"token": token, "password": "expired-password"}, 400)
}
