package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"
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
	limit := int64(64 << 10)
	if method == "getUpdates" {
		// A batch includes other messages and attachments. A truncated batch
		// would be fetched forever because polling cannot advance its offset.
		limit = 4 << 20
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, limit)).Decode(&body); err != nil || body.OK == nil {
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
