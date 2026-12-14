package main

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
	"github.com/jackc/pgx/v5"
)

const sessionLifetime = 24 * time.Hour
const passwordIterations = 600000

var errUnauthorized = errors.New("требуется вход")

type session struct {
	userID      int64
	authVersion int64
	expires     time.Time
}

type sessions struct {
	store *db.DB
	admin bool
	// In-memory fixtures are only used by handler tests.
	mu     sync.Mutex
	values map[string]session
}

func hashPassword(password string) (string, error) {
	if len(password) < 8 || len(password) > 128 {
		return "", db.ErrValidation
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := pbkdf2.Key(sha256.New, password, salt, passwordIterations, 32)
	if err != nil {
		return "", err
	}
	return "pbkdf2-sha256$" + hex.EncodeToString(salt) + "$" + hex.EncodeToString(key), nil
}

func checkPassword(password, hash string) bool {
	parts := strings.Split(hash, "$")
	if len(parts) != 3 || parts[0] != "pbkdf2-sha256" {
		return false
	}
	salt, err := hex.DecodeString(parts[1])
	if err != nil || len(salt) != 16 {
		return false
	}
	expected, err := hex.DecodeString(parts[2])
	if err != nil || len(expected) != 32 {
		return false
	}
	key, err := pbkdf2.Key(sha256.New, password, salt, passwordIterations, 32)
	return err == nil && subtle.ConstantTimeCompare(key, expected) == 1
}

func login(w http.ResponseWriter, r *http.Request, store *db.DB, sessions *sessions) {
	loginForRole(w, r, store, sessions, false)
}

func loginForRole(w http.ResponseWriter, r *http.Request, store *db.DB, sessions *sessions, admin bool) {
	var input struct {
		Email    string `json:"email"`
		Login    string `json:"login"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	if len(input.Password) < 8 || len(input.Password) > 128 {
		sendJSON(w, 401, map[string]string{"error": "Неверный логин, email или пароль"})
		return
	}
	identity := input.Login
	if identity == "" {
		identity = input.Email
	}
	credentials, err := store.GetUserForLogin(r.Context(), identity)
	if err != nil && !errors.Is(err, db.ErrNotFound) && !errors.Is(err, db.ErrValidation) {
		sendError(w, err)
		return
	}
	// Unknown users still require the same password computation.
	hash := "pbkdf2-sha256$00000000000000000000000000000000$0000000000000000000000000000000000000000000000000000000000000000"
	if err == nil {
		hash = credentials.PasswordHash
	}
	valid := checkPassword(input.Password, hash)
	if err != nil || !valid || credentials.Status != "active" {
		sendJSON(w, 401, map[string]string{"error": "Неверный логин, email или пароль"})
		return
	}
	if admin && credentials.Role != "admin" {
		sendJSON(w, 401, map[string]string{"error": "Неверный логин, email или пароль"})
		return
	}
	if !admin && credentials.Role != "teacher" && credentials.Role != "student" {
		sendJSON(w, 403, map[string]string{"error": "Доступ запрещён"})
		return
	}
	sendSession(w, sessions, credentials.ID, credentials.AuthVersion)
}

func newToken() (string, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw[:]), nil
}

func (sessions *sessions) issue(userID, authVersion int64) (string, error) {
	token, err := newToken()
	if err != nil {
		return "", err
	}
	now := time.Now()
	if sessions.store != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		digest := sha256.Sum256([]byte(token))
		_, err = sessions.store.Pool.Exec(ctx, `WITH expired AS (DELETE FROM login_sessions WHERE expires_at<=now() OR (user_id=$2 AND auth_version<$3))
 INSERT INTO login_sessions(token_hash,user_id,auth_version,admin,expires_at) VALUES($1,$2,$3,$4,$5)`, digest[:], userID, authVersion, sessions.admin, now.Add(sessionLifetime))
		if err != nil {
			return "", err
		}
		return token, nil
	}
	sessions.mu.Lock()
	defer sessions.mu.Unlock()
	for key, value := range sessions.values {
		if !now.Before(value.expires) || (value.userID == userID && value.authVersion < authVersion) {
			delete(sessions.values, key)
		}
	}
	sessions.values[token] = session{userID: userID, authVersion: authVersion, expires: now.Add(sessionLifetime)}
	return token, nil
}

func sendSession(w http.ResponseWriter, sessions *sessions, userID, authVersion int64) {
	token, err := sessions.issue(userID, authVersion)
	if err != nil {
		sendError(w, err)
		return
	}
	sendJSON(w, 200, map[string]string{"token": token})
}

func currentUser(r *http.Request, store *db.DB, sessions *sessions) (*db.User, error) {
	header := r.Header.Get("Authorization")
	if !strings.HasPrefix(header, "Bearer ") {
		return nil, errUnauthorized
	}
	token := strings.TrimPrefix(header, "Bearer ")
	var value session
	if sessions.store != nil {
		digest := sha256.Sum256([]byte(token))
		err := sessions.store.Pool.QueryRow(r.Context(), `SELECT user_id,auth_version FROM login_sessions
 WHERE token_hash=$1 AND admin=$2 AND expires_at>now()`, digest[:], sessions.admin).Scan(&value.userID, &value.authVersion)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errUnauthorized
		}
		if err != nil {
			return nil, err
		}
	} else {
		sessions.mu.Lock()
		value = sessions.values[token]
		sessions.mu.Unlock()
		if !time.Now().Before(value.expires) {
			return nil, errUnauthorized
		}
	}
	user, err := store.GetUser(r.Context(), value.userID)
	if errors.Is(err, db.ErrNotFound) || (err == nil && (user.Status != "active" || user.AuthVersion != value.authVersion)) {
		_ = sessions.revoke(r.Context(), token)
		return nil, errUnauthorized
	}
	return user, err
}

// Browser WebSockets and direct protected downloads cannot attach an
// Authorization header. Only routes that opt in use the Django session cookie.
func boardActor(store *db.DB, sessions *sessions) func(*http.Request) (int64, bool) {
	return func(r *http.Request) (int64, bool) {
		if r.Header.Get("Authorization") == "" {
			cookie, err := r.Cookie("go_session")
			if err != nil {
				return 0, false
			}
			r = r.Clone(r.Context())
			r.Header.Set("Authorization", "Bearer "+cookie.Value)
		}
		user, err := currentUser(r, store, sessions)
		if err != nil {
			return 0, false
		}
		return user.ID, true
	}
}

func logout(w http.ResponseWriter, r *http.Request, sessions *sessions) {
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if err := sessions.revoke(r.Context(), token); err != nil {
		sendError(w, err)
		return
	}
	sendJSON(w, 200, map[string]bool{"ok": true})
}
func (sessions *sessions) revoke(ctx context.Context, token string) error {
	if sessions.store != nil {
		digest := sha256.Sum256([]byte(token))
		_, err := sessions.store.Pool.Exec(ctx, "DELETE FROM login_sessions WHERE token_hash=$1 AND admin=$2", digest[:], sessions.admin)
		return err
	}
	sessions.mu.Lock()
	delete(sessions.values, token)
	sessions.mu.Unlock()
	return nil
}

func sendJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func sendError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errUnauthorized):
		sendJSON(w, 401, map[string]string{"error": "Требуется вход"})
	case errors.Is(err, db.ErrNotFound):
		sendJSON(w, 404, map[string]string{"error": "Запись не найдена"})
	case errors.Is(err, db.ErrConflict), errors.Is(err, db.ErrWorksheetConflict), errors.Is(err, db.ErrWorksheetLocked), errors.Is(err, db.ErrWorkClosed), errors.Is(err, db.ErrAttemptLocked), errors.Is(err, db.ErrRevisionConflict), errors.Is(err, db.ErrAttemptLimit), errors.Is(err, db.ErrIncompleteGrading):
		sendJSON(w, 409, map[string]string{"error": "Запись уже существует"})
	case errors.Is(err, db.ErrValidation):
		sendJSON(w, 400, map[string]string{"error": "Некорректные параметры"})
	default:
		log.Print(err)
		sendJSON(w, 503, map[string]string{"error": "Ошибка сервера"})
	}
}

func readJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2*1024*1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		sendError(w, db.ErrValidation)
		return false
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		sendError(w, db.ErrValidation)
		return false
	}
	return true
}
