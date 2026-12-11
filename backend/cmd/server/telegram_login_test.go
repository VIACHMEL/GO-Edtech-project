package main

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// All updates and Bot API responses in this test are local fixtures.
func TestBotConfirmedLoginHTTP(t *testing.T) {
	f := connectedFixture(t)
	var prompt map[string]any
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/sendMessage" {
			if err := json.NewDecoder(r.Body).Decode(&prompt); err != nil {
				t.Error(err)
			}
		}
		w.Write([]byte(`{"ok":true,"result":true}`))
	}))
	defer mock.Close()
	f.account.telegram = &telegramClient{username: "fixture_bot", baseURL: mock.URL, client: mock.Client()}
	chat := f.teacher.ID * 1000
	if _, err := f.store.Pool.Exec(context.Background(), "UPDATE users SET telegram_id=$2 WHERE id=$1", f.teacher.ID, chat); err != nil {
		t.Fatal(err)
	}
	type handoff struct {
		URL     string
		Ticket  string
		Browser string `json:"browser_secret"`
		Label   string
	}
	start := func() handoff {
		t.Helper()
		var h handoff
		decoded(t, f.json("POST", "/auth/telegram/start", "", nil, 200), &h)
		u, err := url.Parse(h.URL)
		if err != nil || u.Host != "t.me" || u.Path != "/fixture_bot" || u.Query().Get("start") != "signin_"+h.Ticket || h.Ticket == "" || h.Label == "" || len(h.Browser) < 32 || strings.Contains(h.URL, h.Browser) {
			t.Fatal("invalid Split browser and bot handoff")
		}
		return h
	}
	botUpdate := func(data string) {
		t.Helper()
		var u telegramUpdate
		if err := json.Unmarshal([]byte(data), &u); err != nil {
			t.Fatal(err)
		}
		if linked, err := f.account.consumeTelegramUpdate(context.Background(), u, time.Now()); err != nil || linked {
			t.Fatalf("login must not relink an account: linked=%v, err=%v", linked, err)
		}
	}
	openBot := func(h handoff) {
		t.Helper()
		prompt = nil
		botUpdate(fmt.Sprintf(`{"message":{"text":"/start signin_%s","chat":{"id":%d,"type":"private"},"from":{"id":%d}}}`, h.Ticket, chat, chat))
		if prompt == nil || !strings.Contains(fmt.Sprint(prompt["text"]), h.Label) || !strings.Contains(fmt.Sprint(prompt["reply_markup"]), "approve_"+h.Ticket) || !strings.Contains(fmt.Sprint(prompt["reply_markup"]), "cancel_"+h.Ticket) {
			t.Fatal("private start did not send matching confirmation and cancel choices")
		}
	}
	decide := func(h handoff, action string, id int64) {
		botUpdate(fmt.Sprintf(`{"callback_query":{"id":"fixture","data":"%s_%s","message":{"message_id":12,"chat":{"type":"private","id":%d}},"from":{"id":%d,"username":"fixture"}}}`, action, h.Ticket, id, id))
	}
	status := func(h handoff, finish bool, code int) map[string]string {
		t.Helper()
		var result map[string]string
		decoded(t, f.json("POST", "/auth/telegram/status", "", map[string]any{"ticket": h.Ticket, "browser_secret": h.Browser, "finish": finish}, code), &result)
		return result
	}
	h := start()
	openBot(h)
	if result := status(h, true, 200); result["state"] != "pending" || result["token"] != "" {
		t.Fatal("opening bot alone logged in")
	}
	decide(h, "approve", chat)
	status(h, true, 403) // a notifications-only binding isn't an authenticator
	teacher := f.tokens[f.teacher.ID]
	f.json("POST", "/me/telegram/login-setting", teacher, map[string]any{"enabled": true, "password": "fixture-password"}, 200)
	h = start()
	other := start()
	openBot(h)
	decide(h, "approve", chat+1)
	if result := status(h, true, 200); result["state"] != "pending" {
		t.Fatal("different private chat changed the request")
	}
	decide(h, "approve", chat)
	if result := status(h, false, 200); result["state"] != "approved" || result["token"] != "" {
		t.Fatal("read-only view consumed login")
	}
	wrong := h
	wrong.Browser = other.Browser
	status(wrong, true, 404)
	got := status(h, true, 200)
	if got["token"] == "" || got["role"] != "teacher" {
		t.Fatal("confirmed request did not sign in the correct role")
	}
	f.json("GET", "/me/account", got["token"], nil, 200)
	status(h, true, 404)
	h = start()
	openBot(h)
	decide(h, "cancel", chat)
	status(h, true, 403)
	// A still-open browser must not collect an approval after the owner revoked the method.
	h = start()
	openBot(h)
	decide(h, "approve", chat)
	f.json("POST", "/me/telegram/login-setting", teacher, map[string]any{"enabled": false}, 200)
	status(h, true, 403)
	f.json("GET", "/me/account", got["token"], nil, 401)
}

func TestTelegramLoginTicketExpiresOnDeadline(t *testing.T) {
	t0 := time.Unix(1_800_000_000, 0)
	var raw [32]byte
	binary.BigEndian.PutUint32(raw[:4], uint32(t0.Add(telegramLoginTTL).Unix()))
	copy(raw[4:], []byte("synthetic-browser-only-fixture"))
	ticket := loginTicket(hex.EncodeToString(raw[:]))
	if _, ok := ticketExpiry(ticket, t0); !ok {
		t.Fatal("fresh ticket was not accepted")
	}
	if _, ok := ticketExpiry(ticket, t0.Add(telegramLoginTTL)); ok {
		t.Fatal("expired ticket accepted")
	}
	if len("signin_"+ticket) > 64 || len("approve_"+ticket) > 64 {
		t.Fatal("Telegram payload exceeds API limits")
	}
}
