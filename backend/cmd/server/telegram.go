package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
)

var errTelegramUnavailable = errors.New("Telegram недоступен")
var errTelegramRateLimit = errors.New("Telegram ограничил частоту запросов")
var errTelegramUnconfirmed = errors.New("Telegram не подтвердил отправку. Проверьте чат получателя перед новым напоминанием.")
var botUsername = regexp.MustCompile(`^[A-Za-z0-9_]{5,32}$`)

type telegramClient struct {
	token, username, baseURL string
	client                   *http.Client
}

func loadTelegram() *telegramClient {
	token := strings.TrimSpace(os.Getenv("TELEGRAM_BOT_TOKEN"))
	if token == "" {
		return nil
	}
	telegram := &telegramClient{
		token: token, username: strings.TrimPrefix(strings.TrimSpace(os.Getenv("TELEGRAM_BOT_USERNAME")), "@"),
		baseURL: "https://api.telegram.org/bot" + token,
		client: &http.Client{Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
	}
	if telegram.username == "" {
		var bot struct {
			Username string `json:"username"`
			IsBot    bool   `json:"is_bot"`
		}
		if err := telegram.call(context.Background(), "getMe", struct{}{}, &bot); err != nil || !bot.IsBot {
			log.Print("Telegram отключён: не удалось получить имя бота")
			return nil
		}
		telegram.username = bot.Username
	}
	if !botUsername.MatchString(telegram.username) {
		log.Print("Telegram отключён: некорректное имя бота")
		return nil
	}
	return telegram
}

// Ошибки HTTP-клиента содержат URL с токеном: наружу возвращаем только общую ошибку.
func (t *telegramClient) call(ctx context.Context, method string, input, output any) error {
	data, err := json.Marshal(input)
	if err != nil {
		return errTelegramUnavailable
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, t.baseURL+"/"+method, bytes.NewReader(data))
	if err != nil {
		return errTelegramUnavailable
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := t.client.Do(request)
	if err != nil {
		return errTelegramUnconfirmed
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusTooManyRequests {
		return errTelegramRateLimit
	}
	var body struct {
		OK        *bool           `json:"ok"`
		ErrorCode int             `json:"error_code"`
		Result    json.RawMessage `json:"result"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 64*1024)).Decode(&body); err != nil || body.OK == nil {
		return errTelegramUnconfirmed
	}
	if body.ErrorCode == http.StatusTooManyRequests {
		return errTelegramRateLimit
	}
	if !*body.OK {
		return errTelegramUnavailable
	}
	if response.StatusCode != http.StatusOK {
		return errTelegramUnconfirmed
	}
	if output != nil && json.Unmarshal(body.Result, output) != nil {
		return errTelegramUnavailable
	}
	return nil
}

type telegramLogin struct {
	ID        int64  `json:"id"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name,omitempty"`
	Username  string `json:"username,omitempty"`
	PhotoURL  string `json:"photo_url,omitempty"`
	AuthDate  int64  `json:"auth_date"`
	Hash      string `json:"hash"`
}

func (t *telegramClient) verify(input telegramLogin, now time.Time) (db.TelegramProof, error) {
	stamp := time.Unix(input.AuthDate, 0)
	hash, err := hex.DecodeString(input.Hash)
	if err != nil || len(hash) != sha256.Size || input.ID <= 0 || input.FirstName == "" ||
		stamp.After(now.Add(30*time.Second)) || !now.Before(stamp.Add(5*time.Minute)) {
		return db.TelegramProof{}, db.ErrValidation
	}
	fields := []string{
		"id=" + strconv.FormatInt(input.ID, 10), "first_name=" + input.FirstName,
		"auth_date=" + strconv.FormatInt(input.AuthDate, 10),
	}
	for key, value := range map[string]string{"last_name": input.LastName, "username": input.Username, "photo_url": input.PhotoURL} {
		if value != "" {
			fields = append(fields, key+"="+value)
		}
	}
	sort.Strings(fields)
	secret := sha256.Sum256([]byte(t.token))
	mac := hmac.New(sha256.New, secret[:])
	mac.Write([]byte(strings.Join(fields, "\n")))
	if !hmac.Equal(mac.Sum(nil), hash) {
		return db.TelegramProof{}, db.ErrValidation
	}
	return db.TelegramProof{ID: input.ID, Username: input.Username, Hash: hash, ExpiresAt: stamp.Add(5 * time.Minute)}, nil
}
