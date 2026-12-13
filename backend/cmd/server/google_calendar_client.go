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

// A logical operation can refresh an access token, inspect the calendar and create or update an event.
// Keep the overall budget below Django's 15-second deadline; individual calls remain bounded.
const googleFlowTimeout = 12 * time.Second

var (
	errGoogleSetup     = errors.New("Google не принял настройки приложения. Попросите администратора проверить OAuth-клиент и включить Google Calendar API.")
	errGoogleReconnect = errors.New("Google не подтвердил доступ к календарю. Отключите календарь, если он ещё подключён, и подключите его заново с разрешением на события.")
	errGoogleGrant     = errors.New("google oauth grant rejected")
)

func googleProblemCode(err error) string {
	switch {
	case errors.Is(err, errGoogleSetup):
		return "google_setup"
	case errors.Is(err, errGoogleReconnect):
		return "google_reconnect"
	default:
		return ""
	}
}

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
		clientID: strings.TrimSpace(os.Getenv("GOOGLE_CALENDAR_CLIENT_ID")), clientSecret: strings.TrimSpace(os.Getenv("GOOGLE_CALENDAR_CLIENT_SECRET")),
		redirectURL: strings.TrimSpace(os.Getenv("GOOGLE_CALENDAR_REDIRECT_URL")),
		consentURL:  "https://accounts.google.com/o/oauth2/v2/auth", tokenURL: "https://oauth2.googleapis.com/token",
		apiURL: "https://www.googleapis.com/calendar/v3",
		client: &http.Client{Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}
	rawKey := strings.TrimSpace(os.Getenv("GOOGLE_CALENDAR_ENCRYPTION_KEY"))
	key, err := base64.StdEncoding.DecodeString(rawKey)
	redirect, redirectErr := url.Parse(client.redirectURL)
	var problems []string
	if client.clientID == "" {
		problems = append(problems, "GOOGLE_CALENDAR_CLIENT_ID (не задан)")
	}
	if client.clientSecret == "" {
		problems = append(problems, "GOOGLE_CALENDAR_CLIENT_SECRET (не задан)")
	}
	if err != nil || len(key) != 32 {
		problems = append(problems, "GOOGLE_CALENDAR_ENCRYPTION_KEY (нужен Base64 от 32 байт)")
	}
	if redirectErr != nil || redirect.User != nil || redirect.Host == "" || redirect.RawQuery != "" || redirect.ForceQuery || redirect.Fragment != "" ||
		redirect.Path != "/teacher/calendar/google/callback/" ||
		(redirect.Scheme != "https" && !(redirect.Scheme == "http" && (redirect.Hostname() == "localhost" || redirect.Hostname() == "127.0.0.1"))) {
		problems = append(problems, "GOOGLE_CALENDAR_REDIRECT_URL (нужен полный URI возврата)")
	}
	if len(problems) > 0 {
		// Only fixed setting names/instructions, never values, callback parameters or provider bodies.
		log.Printf("google-calendar: интеграция отключена; проверьте %s", strings.Join(problems, ", "))
		return client
	}
	log.Print("google-calendar: конфигурация Go загружена")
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
	if errors.Is(err, errGoogleGrant) {
		if fields.Get("grant_type") == "refresh_token" {
			return googleToken{}, errGoogleReconnect
		}
		// Expired or already used code: the teacher can restart consent without changing server settings.
		return googleToken{}, db.ErrValidation
	}
	if err != nil {
		return googleToken{}, err
	}
	if status != http.StatusOK || token.Access == "" {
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
	if err := g.providerError(endpoint, response); err != nil {
		return response.StatusCode, err
	}
	if output != nil && response.StatusCode == http.StatusOK && json.NewDecoder(io.LimitReader(response.Body, 4<<20)).Decode(output) != nil {
		return 0, errGoogleUnavailable
	}
	return response.StatusCode, nil
}

// Inspect only allowlisted machine codes. Raw provider messages can contain user or client data.
func (g *googleCalendar) providerError(endpoint string, response *http.Response) error {
	switch response.StatusCode {
	case http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden:
	default:
		return nil
	}
	decoder := json.NewDecoder(io.LimitReader(response.Body, 16<<10))
	if endpoint == g.tokenURL {
		var problem struct {
			Code string `json:"error"`
		}
		if decoder.Decode(&problem) == nil {
			switch problem.Code {
			case "invalid_grant":
				return errGoogleGrant
			case "invalid_client", "unauthorized_client", "redirect_uri_mismatch":
				return errGoogleSetup
			}
		}
	} else if response.StatusCode == http.StatusUnauthorized {
		// Each Calendar operation already obtained a fresh access token.
		return errGoogleReconnect
	} else if response.StatusCode == http.StatusForbidden {
		var problem struct {
			Error struct {
				Errors  []struct{ Reason string } `json:"errors"`
				Details []struct{ Reason string } `json:"details"`
			} `json:"error"`
		}
		if decoder.Decode(&problem) == nil {
			for _, item := range problem.Error.Errors {
				switch item.Reason {
				case "accessNotConfigured":
					return errGoogleSetup
				case "insufficientPermissions":
					return errGoogleReconnect
				}
			}
			for _, item := range problem.Error.Details {
				switch item.Reason {
				case "SERVICE_DISABLED", "ACCESS_DENIED":
					return errGoogleSetup
				case "ACCESS_TOKEN_SCOPE_INSUFFICIENT":
					return errGoogleReconnect
				}
			}
		}
	}
	return nil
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
	if err != nil {
		return err
	}
	if status != http.StatusOK && status != http.StatusCreated {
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
		if err != nil {
			return nil, err
		}
		if status != http.StatusOK || data.Zone == "" {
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
