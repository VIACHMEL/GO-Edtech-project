package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
)

// Только состояние интеграций: готовый клиент Telegram, SMTP и короткий лимит отправки.
type accountAPI struct {
	store     *db.DB
	sessions  *sessions
	telegram  *telegramClient
	mail      *resetMailer
	mailSlots chan struct{}
	mu        sync.Mutex
	reminders map[int64]time.Time
}

func (a *accountAPI) register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/me/account", a.settings)
	mux.HandleFunc("PATCH /api/v1/me/account", a.settings)
	mux.HandleFunc("POST /api/v1/me/password", a.password)
	mux.HandleFunc("GET /api/v1/auth/telegram/config", a.telegramConfig)
	mux.HandleFunc("POST /api/v1/auth/telegram", a.telegramAccount)
	mux.HandleFunc("POST /api/v1/me/telegram", a.telegramAccount)
	mux.HandleFunc("DELETE /api/v1/me/telegram", a.telegramAccount)
	mux.HandleFunc("POST /api/v1/auth/password/reset/request", a.requestReset)
	mux.HandleFunc("POST /api/v1/auth/password/reset/confirm", a.confirmReset)
	mux.HandleFunc("POST /api/v1/assignments/{id}/remind", a.remind)
}

func (a *accountAPI) settings(w http.ResponseWriter, r *http.Request) {
	user, err := currentUser(r, a.store, a.sessions)
	if err != nil {
		sendError(w, err)
		return
	}
	account, err := a.store.GetAccountSettings(r.Context(), user.ID)
	if err != nil {
		sendError(w, err)
		return
	}
	if r.Method == http.MethodPatch {
		var input struct {
			Username  *string `json:"username"`
			Reminders *bool   `json:"telegram_reminders"`
		}
		if !readJSON(w, r, &input) {
			return
		}
		if input.Reminders != nil && *input.Reminders && !account.TelegramLinked {
			sendJSON(w, 409, map[string]string{"error": "Сначала привяжите Telegram"})
			return
		}
		account, err = a.store.UpdateAccountSettings(r.Context(), user.ID, user.AuthVersion, input.Username, input.Reminders)
		if err != nil {
			sendError(w, err)
			return
		}
	}
	sendJSON(w, 200, account)
}

func (a *accountAPI) password(w http.ResponseWriter, r *http.Request) {
	user, err := currentUser(r, a.store, a.sessions)
	if err != nil {
		sendError(w, err)
		return
	}
	var input struct {
		Current string `json:"current_password"`
		New     string `json:"new_password"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	credentials, err := a.store.GetUserByEmail(r.Context(), user.Email)
	if err != nil {
		sendError(w, err)
		return
	}
	if len(input.Current) > 128 || !checkPassword(input.Current, credentials.PasswordHash) {
		sendJSON(w, 403, map[string]string{"error": "Текущий пароль указан неверно"})
		return
	}
	hash, err := hashPassword(input.New)
	if err != nil {
		sendError(w, err)
		return
	}
	version, err := a.store.ChangePassword(r.Context(), user.ID, user.AuthVersion, hash)
	if err != nil {
		sendError(w, err)
		return
	}
	sendSession(w, a.sessions, user.ID, version)
}

func (a *accountAPI) telegramConfig(w http.ResponseWriter, r *http.Request) {
	username := ""
	if a.telegram != nil {
		username = a.telegram.username
	}
	sendJSON(w, 200, map[string]any{"enabled": a.telegram != nil, "bot_username": username})
}

func (a *accountAPI) telegramAccount(w http.ResponseWriter, r *http.Request) {
	var user *db.User
	var err error
	login := r.URL.Path == "/api/v1/auth/telegram"
	if !login {
		user, err = currentUser(r, a.store, a.sessions)
		if err != nil {
			sendError(w, err)
			return
		}
	}
	// Отвязка доступна и при отключённом боте: она меняет только нашу БД.
	if r.Method == http.MethodDelete {
		account, version, err := a.store.UnlinkTelegram(r.Context(), user.ID, user.AuthVersion)
		if err != nil {
			sendError(w, err)
			return
		}
		token, err := a.sessions.issue(user.ID, version)
		if err != nil {
			sendError(w, err)
			return
		}
		sendJSON(w, 200, struct {
			*db.AccountSettings
			Token string `json:"token"`
		}{account, token})
		return
	}
	if a.telegram == nil {
		sendJSON(w, 503, map[string]string{"error": "Вход и привязка Telegram не настроены"})
		return
	}
	var input telegramLogin
	if !readJSON(w, r, &input) {
		return
	}
	proof, err := a.telegram.verify(input, time.Now())
	if err != nil {
		sendError(w, err)
		return
	}
	if login {
		credentials, err := a.store.LoginTelegram(r.Context(), proof)
		if err != nil {
			sendError(w, err)
			return
		}
		sendSession(w, a.sessions, credentials.ID, credentials.AuthVersion)
		return
	}
	account, err := a.store.LinkTelegram(r.Context(), user.ID, user.AuthVersion, proof)
	if err != nil {
		sendError(w, err)
		return
	}
	sendJSON(w, 200, account)
}

func (a *accountAPI) requestReset(w http.ResponseWriter, r *http.Request) {
	if a.mail == nil {
		sendJSON(w, 503, map[string]string{"error": "Восстановление по email сейчас не настроено"})
		return
	}
	var input struct {
		Email string `json:"email"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	select {
	case a.mailSlots <- struct{}{}:
	default:
		sendJSON(w, 503, map[string]string{"error": "Почтовый сервис занят. Повторите позже"})
		return
	}
	// Проверка адреса и доставка идут в фоне: ответ не раскрывает наличие аккаунта.
	go func() {
		defer func() { <-a.mailSlots }()
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		token, err := newToken()
		if err != nil {
			log.Print("Не удалось подготовить восстановление пароля")
			return
		}
		hash := sha256.Sum256([]byte(token))
		tokenHash := hex.EncodeToString(hash[:])
		email, err := a.store.IssuePasswordReset(ctx, input.Email, tokenHash)
		if errors.Is(err, db.ErrNotFound) || errors.Is(err, db.ErrValidation) {
			return
		}
		if err != nil {
			log.Print("Не удалось сохранить запрос восстановления пароля")
			return
		}
		if err := a.mail.send(ctx, email, token); err != nil {
			// Не печатаем адрес, SMTP-ошибку и ссылку с токеном.
			log.Print("Не удалось отправить письмо восстановления пароля")
			cleanup, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			if err := a.store.DiscardPasswordReset(cleanup, tokenHash); err != nil {
				log.Print("Не удалось отменить недоставленную ссылку восстановления")
			}
		}
	}()
	sendJSON(w, http.StatusAccepted, map[string]bool{"ok": true})
}

func (a *accountAPI) confirmReset(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	raw, err := hex.DecodeString(input.Token)
	if err != nil || len(raw) != 32 {
		sendError(w, db.ErrValidation)
		return
	}
	hash := sha256.Sum256([]byte(input.Token))
	tokenHash := hex.EncodeToString(hash[:])
	valid, err := a.store.IsPasswordResetValid(r.Context(), tokenHash)
	if err != nil {
		sendError(w, err)
		return
	}
	if !valid {
		sendJSON(w, 400, map[string]string{"error": "Ссылка недействительна или истекла"})
		return
	}
	passwordHash, err := hashPassword(input.Password)
	if err != nil {
		sendError(w, err)
		return
	}
	if err := a.store.ConsumePasswordReset(r.Context(), tokenHash, passwordHash); err != nil {
		sendError(w, err)
		return
	}
	sendJSON(w, 200, map[string]bool{"ok": true})
}

func (a *accountAPI) remind(w http.ResponseWriter, r *http.Request) {
	user, err := currentUser(r, a.store, a.sessions)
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
	assignment, err := a.store.GetAssignment(r.Context(), user.ID, id)
	if err != nil {
		sendError(w, err)
		return
	}
	if assignment.AssignedBy != user.ID {
		sendError(w, db.ErrNotFound)
		return
	}
	if a.telegram == nil {
		sendJSON(w, 503, map[string]string{"error": "Доставка в Telegram не настроена"})
		return
	}
	now := time.Now()
	attempts, err := a.store.ListAssignmentAttempts(r.Context(), user.ID, id)
	if err != nil {
		sendError(w, err)
		return
	}
	if assignment.Status != "active" || (assignment.DueAt != nil && assignment.DueAt.Before(now)) ||
		(len(attempts) > 0 && attempts[len(attempts)-1].Status != "draft") {
		sendJSON(w, 409, map[string]string{"error": "Напоминание доступно только для действующей несданной работы"})
		return
	}
	chatID, err := a.store.GetStudentTelegramForTeacher(r.Context(), user.ID, assignment.StudentID)
	if errors.Is(err, db.ErrNotFound) {
		sendJSON(w, 409, map[string]string{"error": "Ученик не подключил Telegram или отключил напоминания"})
		return
	}
	if err != nil {
		sendError(w, err)
		return
	}
	a.mu.Lock()
	for key, sent := range a.reminders {
		if now.Sub(sent) >= time.Minute {
			delete(a.reminders, key)
		}
	}
	_, repeated := a.reminders[id]
	if !repeated {
		a.reminders[id] = now
	}
	a.mu.Unlock()
	if repeated {
		sendJSON(w, 429, map[string]string{"error": "Повторное напоминание доступно через минуту"})
		return
	}
	deadline := "без срока"
	if assignment.DueAt != nil {
		deadline = assignment.DueAt.In(lessonLocation).Format("02.01.2006 15:04 МСК")
	}
	err = a.telegram.call(r.Context(), "sendMessage", map[string]any{
		"chat_id": chatID, "text": fmt.Sprintf("Напоминание о домашней работе «%s». Срок: %s.", assignment.WorksheetTitle, deadline),
	}, nil)
	if err != nil {
		a.mu.Lock()
		if a.reminders[id] == now {
			delete(a.reminders, id)
		}
		a.mu.Unlock()
		status := http.StatusServiceUnavailable
		if errors.Is(err, errTelegramRateLimit) {
			status = http.StatusTooManyRequests
		}
		sendJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	sendJSON(w, 200, map[string]bool{"sent": true})
}
