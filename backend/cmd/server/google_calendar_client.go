package main

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
)

const googleCalendarScope = "https://www.googleapis.com/auth/calendar.events.owned"

var errGoogleUnavailable = errors.New("Google Календарь недоступен. Повторите попытку или проверьте подключение.")

type googleCalendar struct {
	store                               *db.DB
	sessions                            *sessions
	client                              *http.Client
	clientID, clientSecret, redirectURL string
	consentURL, tokenURL, apiURL        string
	secrets                             cipher.AEAD
	eventKey                            []byte
}

func loadGoogleCalendar(store *db.DB, sessions *sessions) *googleCalendar {
	client := &googleCalendar{store: store, sessions: sessions,
		clientID: os.Getenv("GOOGLE_CALENDAR_CLIENT_ID"), clientSecret: os.Getenv("GOOGLE_CALENDAR_CLIENT_SECRET"),
		redirectURL: os.Getenv("GOOGLE_CALENDAR_REDIRECT_URL"),
		consentURL:  "https://accounts.google.com/o/oauth2/v2/auth", tokenURL: "https://oauth2.googleapis.com/token",
		apiURL: "https://www.googleapis.com/calendar/v3",
		client: &http.Client{Timeout: 2500 * time.Millisecond, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}
	key, err := base64.StdEncoding.DecodeString(os.Getenv("GOOGLE_CALENDAR_ENCRYPTION_KEY"))
	redirect, redirectErr := url.Parse(client.redirectURL)
	if client.clientID == "" || client.clientSecret == "" || err != nil || len(key) != 32 || redirectErr != nil ||
		redirect.User != nil || redirect.Host == "" || redirect.RawQuery != "" || redirect.Fragment != "" ||
		redirect.Path != "/teacher/calendar/google/callback/" ||
		(redirect.Scheme != "https" && !(redirect.Scheme == "http" && (redirect.Hostname() == "localhost" || redirect.Hostname() == "127.0.0.1"))) {
		if client.clientID != "" || client.clientSecret != "" || client.redirectURL != "" {
			log.Print("Google Календарь отключён: неполная или некорректная конфигурация")
		}
		return client
	}
	block, _ := aes.NewCipher(key)
	client.secrets, _ = cipher.NewGCM(block)
	client.eventKey = key
	return client
}

func (g *googleCalendar) enabled() bool { return g != nil && g.secrets != nil }

func googleRandom() string {
	return base64.RawURLEncoding.EncodeToString(randBytes(32))
}

func randBytes(size int) []byte {
	data := make([]byte, size)
	// Go's crypto/rand.Read always fills the buffer or terminates the process.
	_, _ = rand.Read(data)
	return data
}

func (g *googleCalendar) encrypt(teacher int64, refresh string) []byte {
	nonce := randBytes(g.secrets.NonceSize())
	return g.secrets.Seal(nonce, nonce, []byte(refresh), []byte("edtech-calendar:"+strconv.FormatInt(teacher, 10)))
}

func (g *googleCalendar) decrypt(teacher int64, ciphertext []byte) (string, error) {
	size := g.secrets.NonceSize()
	if len(ciphertext) <= size {
		return "", errGoogleUnavailable
	}
	value, err := g.secrets.Open(nil, ciphertext[:size], ciphertext[size:], []byte("edtech-calendar:"+strconv.FormatInt(teacher, 10)))
	if err != nil {
		return "", errGoogleUnavailable
	}
	return string(value), nil
}

type googleToken struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
	Scope   string `json:"scope"`
}

func (g *googleCalendar) token(ctx context.Context, fields url.Values) (googleToken, error) {
	fields.Set("client_id", g.clientID)
	fields.Set("client_secret", g.clientSecret)
	var token googleToken
	status, err := g.request(ctx, http.MethodPost, g.tokenURL, "", "application/x-www-form-urlencoded", strings.NewReader(fields.Encode()), &token)
	if err != nil || status != http.StatusOK || token.Access == "" {
		return googleToken{}, errGoogleUnavailable
	}
	return token, nil
}

func (g *googleCalendar) access(ctx context.Context, teacher int64, credential []byte) (string, error) {
	refresh, err := g.decrypt(teacher, credential)
	if err != nil {
		return "", err
	}
	token, err := g.token(ctx, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}})
	return token.Access, err
}

func (g *googleCalendar) request(ctx context.Context, method, endpoint, access, contentType string, body io.Reader, output any) (int, error) {
	request, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return 0, errGoogleUnavailable
	}
	if access != "" {
		request.Header.Set("Authorization", "Bearer "+access)
	}
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	response, err := g.client.Do(request)
	if err != nil {
		return 0, errGoogleUnavailable
	}
	defer response.Body.Close()
	if output != nil && response.StatusCode == http.StatusOK && json.NewDecoder(io.LimitReader(response.Body, 4<<20)).Decode(output) != nil {
		return 0, errGoogleUnavailable
	}
	return response.StatusCode, nil
}

type googleEventTime struct {
	DateTime string `json:"dateTime,omitempty"`
	Date     string `json:"date,omitempty"`
}

type googleEvent struct {
	ID           string          `json:"id,omitempty"`
	Summary      string          `json:"summary,omitempty"`
	Status       string          `json:"status,omitempty"`
	Transparency string          `json:"transparency,omitempty"`
	Start        googleEventTime `json:"start"`
	End          googleEventTime `json:"end"`
}

func (d googleEventTime) parse(zone *time.Location) (time.Time, error) {
	if d.DateTime != "" {
		return time.Parse(time.RFC3339, d.DateTime)
	}
	return time.ParseInLocation(time.DateOnly, d.Date, zone)
}

func (g *googleCalendar) eventID(teacher, lesson int64) string {
	mac := hmac.New(sha256.New, g.eventKey)
	fmt.Fprintf(mac, "edtech-calendar-event:%d:%d", teacher, lesson)
	return hex.EncodeToString(mac.Sum(nil))
}

const primaryEvents = "/calendars/primary/events"

func (g *googleCalendar) upsert(ctx context.Context, access string, teacher int64, lesson db.Lesson) error {
	id := g.eventID(teacher, lesson.ID)
	event := googleEvent{Summary: lesson.Title,
		Start: googleEventTime{DateTime: lesson.StartAt.Format(time.RFC3339Nano)},
		End:   googleEventTime{DateTime: lesson.EndAt.Format(time.RFC3339Nano)}}
	patch := func() (int, error) {
		body, _ := json.Marshal(event)
		return g.request(ctx, http.MethodPatch, g.apiURL+primaryEvents+"/"+id, access, "application/json", bytes.NewReader(body), nil)
	}
	status, err := patch()
	if err == nil && (status == http.StatusNotFound || status == http.StatusGone) {
		insert := event
		insert.ID = id
		body, _ := json.Marshal(insert)
		status, err = g.request(ctx, http.MethodPost, g.apiURL+primaryEvents, access, "application/json", bytes.NewReader(body), nil)
		if err == nil && status == http.StatusConflict {
			status, err = patch()
		}
	}
	if err != nil || status != http.StatusOK && status != http.StatusCreated {
		return errGoogleUnavailable
	}
	return nil
}

func (g *googleCalendar) busy(ctx context.Context, access string, from, to time.Time, exclude string) ([]db.CalendarInterval, error) {
	// Google truncates fractional seconds in query bounds. Keep the upper bound inclusive of the partial second.
	upper := to.Truncate(time.Second)
	if upper.Before(to) {
		upper = upper.Add(time.Second)
	}
	query := url.Values{"timeMin": {from.Format(time.RFC3339)}, "timeMax": {upper.Format(time.RFC3339)},
		"singleEvents": {"true"}, "maxResults": {"2500"}, "fields": {"timeZone,nextPageToken,items(id,status,transparency,start,end)"}}
	var intervals []db.CalendarInterval
	for page := 0; page < 10; page++ {
		var data struct {
			Zone  string        `json:"timeZone"`
			Next  string        `json:"nextPageToken"`
			Items []googleEvent `json:"items"`
		}
		status, err := g.request(ctx, http.MethodGet, g.apiURL+primaryEvents+"?"+query.Encode(), access, "", nil, &data)
		if err != nil || status != http.StatusOK || data.Zone == "" {
			return nil, errGoogleUnavailable
		}
		zone, err := time.LoadLocation(data.Zone)
		if err != nil {
			return nil, errGoogleUnavailable
		}
		for _, event := range data.Items {
			if (exclude != "" && event.ID == exclude) || event.Status == "cancelled" || event.Transparency == "transparent" {
				continue
			}
			start, startErr := event.Start.parse(zone)
			end, endErr := event.End.parse(zone)
			if startErr != nil || endErr != nil || !start.Before(end) {
				return nil, errGoogleUnavailable
			}
			if start.Before(to) && end.After(from) {
				intervals = append(intervals, db.CalendarInterval{Start: start, End: end})
			}
		}
		if data.Next == "" {
			return intervals, nil
		}
		query.Set("pageToken", data.Next)
	}
	return nil, errGoogleUnavailable
}

func freeGoogleWindows(from, to time.Time, busy []db.CalendarInterval) []db.CalendarInterval {
	result := make([]db.CalendarInterval, 0)
	sort.Slice(busy, func(i, j int) bool { return busy[i].Start.Before(busy[j].Start) })
	cursor := from
	for _, block := range busy {
		if !block.End.After(cursor) || !block.Start.Before(to) {
			continue
		}
		if cursor.Before(block.Start) {
			result = append(result, db.CalendarInterval{Start: cursor, End: block.Start})
		}
		cursor = block.End
	}
	if cursor.Before(to) {
		result = append(result, db.CalendarInterval{Start: cursor, End: to})
	}
	return result
}
