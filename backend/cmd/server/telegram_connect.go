package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
)

const telegramLinkTTL = 10 * time.Minute

func (a *accountAPI) notifyLesson(teacher int64, lesson db.Lesson, moved bool) {
	select {
	case a.lessonNotificationSlots <- struct{}{}:
	default:
		log.Print("Telegram: очередь уведомлений о занятиях занята")
		return
	}
	go func() {
		defer func() { <-a.lessonNotificationSlots }()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		recipients, err := a.store.LessonTelegramRecipients(ctx, teacher, lesson.ID, lesson.Revision, time.Now())
		if err != nil {
			log.Print("Telegram: не удалось получить получателей уведомления о занятии")
			return
		}
		label := "Назначено занятие"
		if moved {
			label = "Изменилось время занятия"
		}
		instant := lesson.StartAt.UTC()
		zone := "UTC"
		if lessonLocation != nil {
			instant, zone = instant.In(lessonLocation), "МСК"
		}
		text := fmt.Sprintf("%s в GO EdTech: %s. Начало: %s (%s).", label, lesson.Title, instant.Format("02.01.2006 15:04"), zone)
		for _, chat := range recipients {
			if ctx.Err() != nil {
				break
			}
			if err := a.telegram.call(ctx, "sendMessage", map[string]any{"chat_id": chat, "text": text}, nil); err != nil {
				log.Print("Telegram: не удалось доставить уведомление о занятии")
			}
		}
	}()
}

type telegramLink struct {
	userID, authVersion int64
	expires             time.Time
}

type telegramConnections struct {
	mu      sync.Mutex
	pending map[string]telegramLink
}

func (c *telegramConnections) issue(user *db.User, now time.Time) (string, error) {
	var random [24]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", err
	}
	code := base64.RawURLEncoding.EncodeToString(random[:])
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pending == nil {
		c.pending = make(map[string]telegramLink)
	}
	for key, link := range c.pending {
		if !now.Before(link.expires) || link.userID == user.ID {
			delete(c.pending, key)
		}
	}
	if len(c.pending) >= 1000 {
		return "", errTelegramRateLimit
	}
	c.pending[code] = telegramLink{user.ID, user.AuthVersion, now.Add(telegramLinkTTL)}
	return code, nil
}

type telegramUser struct {
	ID       int64
	Username string
	IsBot    bool `json:"is_bot"`
}

type telegramMessage struct {
	ID   int64 `json:"message_id"`
	Text string
	Chat struct {
		ID   int64
		Type string
	}
	From telegramUser
}

type telegramCallback struct {
	ID      string
	Data    string
	From    telegramUser
	Message *telegramMessage
}

type telegramUpdate struct {
	ID       int64 `json:"update_id"`
	Message  *telegramMessage
	Callback *telegramCallback `json:"callback_query"`
}

func (a *accountAPI) startTelegramConnection(w http.ResponseWriter, r *http.Request, user *db.User) {
	code, err := a.telegramConnections.issue(user, time.Now())
	if errors.Is(err, errTelegramRateLimit) {
		sendJSON(w, 429, map[string]string{"error": "Слишком много запросов. Повторите позже."})
		return
	}
	if err != nil {
		sendError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	sendJSON(w, 200, map[string]string{"url": "https://t.me/" + a.telegram.username + "?start=" + code})
}

func (a *accountAPI) consumeTelegramUpdate(ctx context.Context, update telegramUpdate, now time.Time) (bool, error) {
	if a.handleTelegramLoginUpdate(ctx, update, now) {
		return false, nil
	}
	message := update.Message
	if message == nil || message.Chat.Type != "private" || message.From.IsBot ||
		message.From.ID <= 0 || message.Chat.ID != message.From.ID {
		return false, nil
	}
	command, code, ok := strings.Cut(message.Text, " ")
	if !ok || command != "/start" || len(code) != 32 {
		return false, nil
	}
	c := &a.telegramConnections
	c.mu.Lock()
	defer c.mu.Unlock()
	link, found := c.pending[code]
	if !found || !now.Before(link.expires) {
		delete(c.pending, code)
		return false, nil
	}
	hash := sha256.Sum256([]byte(code))
	_, err := a.store.LinkTelegram(ctx, link.userID, link.authVersion, db.TelegramProof{
		ID: message.Chat.ID, Username: message.From.Username, Hash: hash[:], ExpiresAt: link.expires,
	})
	if err == nil || errors.Is(err, db.ErrConflict) || errors.Is(err, db.ErrNotFound) || errors.Is(err, db.ErrValidation) {
		delete(c.pending, code)
	}
	return err == nil, err
}

func (a *accountAPI) pollTelegramConnections(ctx context.Context) {
	if a.telegram == nil {
		return
	}
	timer := time.NewTicker(3 * time.Second)
	defer timer.Stop()
	var offset int64
	var loggedFailure bool
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		var updates []telegramUpdate
		err := a.telegram.call(ctx, "getUpdates", map[string]any{
			"offset": offset, "limit": 8, "allowed_updates": []string{"message", "callback_query"},
		}, &updates)
		if err != nil {
			if !loggedFailure {
				log.Print("Telegram: не удалось получить сообщения бота для привязки")
				loggedFailure = true
			}
			continue
		}
		loggedFailure = false
		for _, update := range updates {
			linked, err := a.consumeTelegramUpdate(ctx, update, time.Now())
			if err != nil && !errors.Is(err, db.ErrConflict) && !errors.Is(err, db.ErrNotFound) && !errors.Is(err, db.ErrValidation) {
				log.Print("Telegram: не удалось сохранить привязку")
				break
			}
			offset = update.ID + 1
			if linked {
				_ = a.telegram.call(ctx, "sendMessage", map[string]any{
					"chat_id": update.Message.Chat.ID,
					"text":    "Telegram подключён к GO EdTech. Включите напоминания в настройках кабинета.",
				}, nil)
			}
		}
	}
}
