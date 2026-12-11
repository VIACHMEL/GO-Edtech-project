package main

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
)

const telegramLoginTTL = 5 * time.Minute
const telegramLoginCapacity = 1024

// Public starts are stateless: only a private chat opening a genuine, unexpired
// ticket consumes a slot. The bot sees the signed ticket, never the browser secret.
var telegramLoginKey = sync.OnceValues(func() ([32]byte, error) {
	var key [32]byte
	_, err := rand.Read(key[:])
	return key, err
})

func loginMAC(data []byte) ([]byte, error) {
	key, err := telegramLoginKey()
	if err != nil {
		return nil, err
	}
	mac := hmac.New(sha256.New, key[:])
	mac.Write(data)
	return mac.Sum(nil)[:16], nil
}

func loginTicket(secret string) string {
	raw, err := hex.DecodeString(secret)
	if err != nil || len(raw) != 32 {
		return ""
	}
	digest := sha256.Sum256(raw)
	data := make([]byte, 20, 36)
	copy(data, raw[:4])
	copy(data[4:], digest[:16])
	mac, err := loginMAC(data)
	if err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(append(data, mac...))
}

func ticketExpiry(ticket string, now time.Time) (time.Time, bool) {
	if len(ticket) != 48 {
		return time.Time{}, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(ticket)
	if err != nil || len(raw) != 36 {
		return time.Time{}, false
	}
	mac, err := loginMAC(raw[:20])
	expires := time.Unix(int64(binary.BigEndian.Uint32(raw[:4])), 0)
	return expires, err == nil && hmac.Equal(mac, raw[20:]) && now.Before(expires)
}

func loginLabel(ticket string) string {
	encoded := sha256.Sum256([]byte(ticket))
	return fmt.Sprintf("%X-%X", encoded[:2], encoded[2:4])
}

func (a *accountAPI) loginInfo(ticket, state string) map[string]string {
	return map[string]string{"ticket": ticket, "state": state, "label": loginLabel(ticket),
		"url": "https://t.me/" + a.telegram.username + "?start=signin_" + ticket}
}

func (a *accountAPI) startTelegramLogin(w http.ResponseWriter, _ *http.Request) {
	if a.telegram == nil {
		sendJSON(w, 503, map[string]string{"error": "Вход через Telegram пока не настроен. Войдите по паролю."})
		return
	}
	var raw [32]byte
	if _, err := rand.Read(raw[4:]); err != nil {
		sendError(w, err)
		return
	}
	binary.BigEndian.PutUint32(raw[:4], uint32(time.Now().Add(telegramLoginTTL).Unix()))
	secret := hex.EncodeToString(raw[:])
	ticket := loginTicket(secret)
	if ticket == "" {
		sendJSON(w, 503, map[string]string{"error": "Не удалось начать вход. Попробуйте ещё раз."})
		return
	}
	info := a.loginInfo(ticket, "pending")
	info["browser_secret"] = secret
	sendJSON(w, 200, info)
}

type telegramLoginRequest struct {
	expires               time.Time
	chat, userID, version int64
	state                 string
}

type telegramLogins struct {
	mu      sync.Mutex
	pending map[string]*telegramLoginRequest
}

func (s *telegramLogins) open(ticket string, chat int64, expires, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pending == nil {
		s.pending = make(map[string]*telegramLoginRequest)
	}
	for key, r := range s.pending {
		if !now.Before(r.expires) {
			delete(s.pending, key)
		}
	}
	if r := s.pending[ticket]; r != nil {
		return r.chat == chat && r.state == "pending"
	}
	if len(s.pending) >= telegramLoginCapacity {
		return false
	}
	s.pending[ticket] = &telegramLoginRequest{expires: expires, chat: chat, state: "pending"}
	return true
}

func (a *accountAPI) telegramLoginStatus(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Ticket  string `json:"ticket"`
		Browser string `json:"browser_secret"`
		Finish  bool   `json:"finish"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	if _, ok := ticketExpiry(input.Ticket, time.Now()); a.telegram == nil || !ok || len(input.Browser) != 64 || !hmac.Equal([]byte(loginTicket(input.Browser)), []byte(input.Ticket)) {
		sendJSON(w, 404, map[string]string{"error": "Запрос истёк или открыт в другом браузере. Начните вход заново."})
		return
	}
	s := &a.telegramLogins
	s.mu.Lock()
	state := "pending"
	var userID, version int64
	if entry := s.pending[input.Ticket]; entry != nil {
		state = entry.state
		if state == "approved" && input.Finish {
			userID, version = entry.userID, entry.version
			entry.state = "spent"
		}
	}
	s.mu.Unlock()
	switch state {
	case "denied":
		sendJSON(w, 403, map[string]string{"error": "Вход не подтверждён. Войти можно по паролю."})
		return
	case "spent":
		sendJSON(w, 404, map[string]string{"error": "Запрос уже завершён. Начните вход заново."})
		return
	case "processing":
		state = "pending"
	}
	if userID == 0 {
		sendJSON(w, 200, a.loginInfo(input.Ticket, state))
		return
	}
	// Unlink, recovery, a password change or disabling bot login revokes the approval.
	user, err := a.store.GetUser(r.Context(), userID)
	if err != nil {
		sendError(w, err)
		return
	}
	if user.Status != "active" || (user.Role != "teacher" && user.Role != "student") || user.AuthVersion != version {
		sendJSON(w, 403, map[string]string{"error": "Доступ к аккаунту изменился. Начните вход заново."})
		return
	}
	token, err := a.sessions.issue(user.ID, version)
	if err != nil {
		sendError(w, err)
		return
	}
	sendJSON(w, 200, map[string]string{"token": token, "role": user.Role})
}

func (a *accountAPI) telegramLoginSetting(w http.ResponseWriter, r *http.Request) {
	user, err := currentUser(r, a.store, a.sessions)
	if err != nil {
		sendError(w, err)
		return
	}
	var input struct {
		Enabled  *bool  `json:"enabled"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	if input.Enabled == nil {
		sendError(w, db.ErrValidation)
		return
	}
	if *input.Enabled {
		if a.telegram == nil {
			sendJSON(w, 503, map[string]string{"error": "Бот Telegram пока не настроен."})
			return
		}
		credentials, err := a.store.GetUserCredentials(r.Context(), user.ID)
		if err != nil {
			sendError(w, err)
			return
		}
		if len(input.Password) > 128 || !checkPassword(input.Password, credentials.PasswordHash) {
			sendJSON(w, 403, map[string]string{"error": "Текущий пароль указан неверно."})
			return
		}
	}
	version, err := a.store.SetTelegramLogin(r.Context(), user.ID, user.AuthVersion, *input.Enabled)
	if errors.Is(err, db.ErrNotFound) {
		sendJSON(w, 409, map[string]string{"error": "Сначала подключите свой Telegram и обновите страницу."})
		return
	}
	if err != nil {
		sendError(w, err)
		return
	}
	sendSession(w, a.sessions, user.ID, version)
}

func (a *accountAPI) handleTelegramLoginUpdate(ctx context.Context, u telegramUpdate, now time.Time) bool {
	if cb := u.Callback; cb != nil {
		action, ticket, ok := strings.Cut(cb.Data, "_")
		if !ok || (action != "approve" && action != "cancel") {
			return false
		}
		reply := "Запрос истёк или уже обработан."
		if _, ok := ticketExpiry(ticket, now); ok && cb.Message != nil && cb.Message.Chat.Type == "private" &&
			!cb.From.IsBot && cb.From.ID > 0 && cb.Message.Chat.ID == cb.From.ID {
			reply = a.decideTelegramLogin(ctx, action, ticket, cb.From, now)
		}
		_ = a.telegram.call(ctx, "answerCallbackQuery", map[string]any{"callback_query_id": cb.ID, "text": reply, "show_alert": true}, nil)
		return true
	}
	m := u.Message
	if m == nil || !strings.HasPrefix(m.Text, "/start signin_") {
		return false
	}
	if m.Chat.Type != "private" || m.From.IsBot || m.From.ID <= 0 || m.Chat.ID != m.From.ID {
		return true
	}
	ticket := strings.TrimPrefix(m.Text, "/start signin_")
	expires, valid := ticketExpiry(ticket, now)
	if !valid || !a.telegramLogins.open(ticket, m.Chat.ID, expires, now) {
		return true
	}
	prompt := "Вход в GO EdTech. Сверьте метку с открытой у вас страницей: " + loginLabel(ticket) +
		". Подтверждайте только вход, который начали сами. Если ссылку прислали, нажмите «Отмена»."
	_ = a.telegram.call(ctx, "sendMessage", map[string]any{
		"chat_id": m.Chat.ID, "text": prompt, "protect_content": true,
		"reply_markup": map[string]any{"inline_keyboard": [][]map[string]string{{
			{"text": "Подтвердить вход", "callback_data": "approve_" + ticket},
			{"text": "Отмена", "callback_data": "cancel_" + ticket},
		}}},
	}, nil)
	return true
}

func (a *accountAPI) decideTelegramLogin(ctx context.Context, action, ticket string, from telegramUser, now time.Time) string {
	s := &a.telegramLogins
	s.mu.Lock()
	entry := s.pending[ticket]
	if entry == nil || !now.Before(entry.expires) || entry.state != "pending" || entry.chat != from.ID {
		s.mu.Unlock()
		return "Запрос истёк или уже обработан."
	}
	if action == "cancel" {
		entry.state = "denied"
		s.mu.Unlock()
		return "Вход отменён."
	}
	entry.state = "processing"
	s.mu.Unlock()
	hash := sha256.Sum256([]byte("bot-login:" + ticket))
	user, err := a.store.LoginTelegram(ctx, db.TelegramProof{ID: from.ID, Username: from.Username, Hash: hash[:], ExpiresAt: entry.expires})
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case err == nil:
		entry.state, entry.userID, entry.version = "approved", user.ID, user.AuthVersion
		return "Вход подтверждён. Вернитесь в тот же браузер."
	case errors.Is(err, db.ErrNotFound), errors.Is(err, db.ErrConflict), errors.Is(err, db.ErrValidation):
		entry.state = "denied"
		return "Вход не разрешён. Войдите по паролю и включите Telegram в настройках безопасности."
	default:
		entry.state = "pending"
		return "Сервис временно недоступен. Попробуйте ещё раз."
	}
}
