package db

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type AccountSettings struct {
	Username             string `json:"username"`
	TelegramLinked       bool   `json:"telegram_linked"`
	TelegramLoginEnabled bool   `json:"telegram_login_enabled"`
	TelegramUsername     string `json:"telegram_username"`
	TelegramReminders    bool   `json:"telegram_reminders"`
}

const accountColumns = `email, COALESCE(username, ''), telegram_id IS NOT NULL, COALESCE(telegram_username, ''), telegram_reminders, telegram_login_enabled`

func scanAccount(row pgx.Row, authVersion *int64) (*AccountSettings, error) {
	var account AccountSettings
	var email string
	columns := []any{&email, &account.Username, &account.TelegramLinked, &account.TelegramUsername, &account.TelegramReminders, &account.TelegramLoginEnabled}
	if authVersion != nil {
		columns = append(columns, authVersion)
	}
	if err := row.Scan(columns...); err != nil {
		return nil, userDBError("read account settings", err)
	}
	if account.Username == "" {
		account.Username = legacyUsername(email)
	}
	return &account, nil
}

func (db *DB) GetAccountSettings(ctx context.Context, id int64) (*AccountSettings, error) {
	return scanAccount(db.Pool.QueryRow(ctx, `SELECT `+accountColumns+` FROM users WHERE id = $1 AND status = 'active'`, id), nil)
}

func (db *DB) UpdateAccountSettings(ctx context.Context, id, version int64, username *string, reminders *bool) (*AccountSettings, error) {
	if username == nil && reminders == nil {
		return nil, ErrValidation
	}
	if username != nil {
		normalized, err := NormalizeUsername(*username)
		if err != nil {
			return nil, err
		}
		username = &normalized
	}
	tx, err := db.Pool.Begin(ctx)
	if err != nil {
		return nil, userDBError("begin username update", err)
	}
	defer tx.Rollback(ctx)
	if username != nil {
		if err := ensureUsernameAvailable(ctx, tx, id, *username, ""); err != nil {
			return nil, err
		}
	}
	account, err := scanAccount(tx.QueryRow(ctx, `UPDATE users
		SET username = COALESCE($3, username), telegram_reminders = COALESCE($4, telegram_reminders), updated_at = NOW()
		WHERE id = $1 AND auth_version = $2 AND status = 'active' AND (NOT COALESCE($4, FALSE) OR telegram_id IS NOT NULL)
		RETURNING `+accountColumns, id, version, username, reminders), nil)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, userDBError("commit username update", err)
	}
	return account, nil
}

// Disable revokes existing sessions, including an approved login not yet collected.
func (db *DB) SetTelegramLogin(ctx context.Context, id, version int64, enabled bool) (int64, error) {
	var next int64
	err := db.Pool.QueryRow(ctx, `UPDATE users SET telegram_login_enabled=$3,
  auth_version=auth_version+CASE WHEN telegram_login_enabled AND NOT $3 THEN 1 ELSE 0 END,
  updated_at=NOW() WHERE id=$1 AND auth_version=$2 AND status='active'
  AND role IN ('teacher','student') AND (NOT $3 OR telegram_id IS NOT NULL)
  RETURNING auth_version`, id, version, enabled).Scan(&next)
	if err != nil {
		return 0, userDBError("set Telegram login preference", err)
	}
	return next, nil
}

type TelegramProof struct {
	ID        int64
	Username  string
	Hash      []byte
	ExpiresAt time.Time
}

func useTelegramProof(ctx context.Context, tx pgx.Tx, proof TelegramProof) error {
	if _, err := tx.Exec(ctx, `DELETE FROM telegram_auth_proofs WHERE expires_at <= clock_timestamp()`); err != nil {
		return userDBError("prune Telegram proofs", err)
	}
	tag, err := tx.Exec(ctx, `INSERT INTO telegram_auth_proofs (hash, expires_at)
		SELECT $1, $2::timestamptz WHERE $2::timestamptz > clock_timestamp()
		ON CONFLICT DO NOTHING`, proof.Hash, proof.ExpiresAt)
	if err != nil {
		return userDBError("use Telegram proof", err)
	}
	if tag.RowsAffected() != 1 {
		return ErrValidation
	}
	return nil
}

func (db *DB) LinkTelegram(ctx context.Context, id, version int64, proof TelegramProof) (*AccountSettings, error) {
	tx, err := db.Pool.Begin(ctx)
	if err != nil {
		return nil, userDBError("begin Telegram link", err)
	}
	defer tx.Rollback(ctx)
	if err := useTelegramProof(ctx, tx, proof); err != nil {
		return nil, err
	}
	account, err := scanAccount(tx.QueryRow(ctx, `UPDATE users
		SET telegram_id = $3, telegram_username = NULLIF($4, ''), updated_at = NOW()
		WHERE id = $1 AND auth_version = $2 AND status = 'active' AND (telegram_id IS NULL OR telegram_id = $3)
		RETURNING `+accountColumns, id, version, proof.ID, proof.Username), nil)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, userDBError("commit Telegram link", err)
	}
	return account, nil
}

func (db *DB) LoginTelegram(ctx context.Context, proof TelegramProof) (*UserCredentials, error) {
	tx, err := db.Pool.Begin(ctx)
	if err != nil {
		return nil, userDBError("begin Telegram login", err)
	}
	defer tx.Rollback(ctx)
	if err := useTelegramProof(ctx, tx, proof); err != nil {
		return nil, err
	}
	user, err := scanCredentials("get linked Telegram account", tx.QueryRow(ctx, `UPDATE users
		SET telegram_username = NULLIF($2, '')
		WHERE telegram_id = $1 AND telegram_login_enabled AND status = 'active' AND role IN ('teacher', 'student')
		RETURNING `+userCredentialColumns, proof.ID, proof.Username))
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, userDBError("commit Telegram login", err)
	}
	return user, nil
}

func (db *DB) UnlinkTelegram(ctx context.Context, id, version int64) (*AccountSettings, int64, error) {
	var newVersion int64
	account, err := scanAccount(db.Pool.QueryRow(ctx, `UPDATE users
		SET telegram_id = NULL, telegram_username = NULL, telegram_reminders = FALSE, telegram_login_enabled = FALSE,
			auth_version = auth_version + 1, updated_at = NOW()
		WHERE id = $1 AND auth_version = $2 AND status = 'active'
		RETURNING `+accountColumns+`, auth_version`, id, version), &newVersion)
	return account, newVersion, err
}

func (db *DB) ChangePassword(ctx context.Context, id, version int64, hash string) (int64, error) {
	var newVersion int64
	err := db.Pool.QueryRow(ctx, `UPDATE users
		SET password_hash = $3, auth_version = auth_version + 1, updated_at = NOW(),
			password_reset_hash = NULL, password_reset_expires_at = NULL
		WHERE id = $1 AND auth_version = $2 AND status = 'active'
		RETURNING auth_version`, id, version, hash).Scan(&newVersion)
	if err != nil {
		return 0, userDBError("change password", err)
	}
	return newVersion, nil
}

// This reservation limits sending but does not replace the user's active link.
type PasswordResetRequest struct {
	UserID      int64
	Email       string
	AuthVersion int64
	RequestedAt time.Time
}

func (db *DB) ReservePasswordReset(ctx context.Context, value string) (*PasswordResetRequest, error) {
	email, err := normalizeUserEmail(value)
	if err != nil || strings.HasSuffix(email, "@local.test") {
		return nil, ErrValidation
	}
	request := new(PasswordResetRequest)
	err = db.Pool.QueryRow(ctx, `UPDATE users SET password_reset_requested_at=clock_timestamp()
  WHERE lower(email)=$1 AND status='active' AND role IN ('teacher','student')
   AND (password_reset_requested_at IS NULL OR password_reset_requested_at<=clock_timestamp()-INTERVAL '1 minute')
  RETURNING id,email,auth_version,password_reset_requested_at`, email).
		Scan(&request.UserID, &request.Email, &request.AuthVersion, &request.RequestedAt)
	if err != nil {
		return nil, userDBError("reserve password reset", err)
	}
	return request, nil
}

// Only a successfully sent, still current request may replace the active link.
func (db *DB) ActivatePasswordReset(ctx context.Context, request *PasswordResetRequest, hash string) error {
	if hash == "" {
		return ErrValidation
	}
	tag, err := db.Pool.Exec(ctx, `UPDATE users SET password_reset_hash=$4,
  password_reset_expires_at=clock_timestamp()+INTERVAL '30 minutes'
  WHERE id=$1 AND auth_version=$2 AND password_reset_requested_at=$3
   AND status='active' AND role IN ('teacher','student')`, request.UserID, request.AuthVersion, request.RequestedAt, hash)
	if err != nil {
		return userDBError("activate password reset", err)
	}
	if tag.RowsAffected() != 1 {
		return ErrNotFound
	}
	return nil
}

func (db *DB) IsPasswordResetValid(ctx context.Context, hash string) (bool, error) {
	var valid bool
	err := db.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT FROM users
		WHERE password_reset_hash = $1 AND password_reset_expires_at > clock_timestamp()
			AND status = 'active' AND role IN ('teacher','student'))`, hash).Scan(&valid)
	return valid, err
}

func (db *DB) ConsumePasswordReset(ctx context.Context, tokenHash, passwordHash string) error {
	tag, err := db.Pool.Exec(ctx, `UPDATE users
		SET password_hash = $2, auth_version = auth_version + 1, updated_at = NOW(),
			password_reset_hash = NULL, password_reset_expires_at = NULL,
			telegram_id = NULL, telegram_username = NULL, telegram_reminders = FALSE, telegram_login_enabled = FALSE
		WHERE password_reset_hash = $1 AND password_reset_expires_at > clock_timestamp()
			AND status = 'active' AND role IN ('teacher','student')`, tokenHash, passwordHash)
	if err != nil {
		return userDBError("consume password reset", err)
	}
	if tag.RowsAffected() != 1 {
		return ErrValidation
	}
	return nil
}

func (db *DB) GetStudentTelegramForTeacher(ctx context.Context, teacherID, studentID int64) (int64, error) {
	var telegramID int64
	err := db.Pool.QueryRow(ctx, `SELECT s.telegram_id FROM teacher_students ts
		JOIN users t ON t.id = ts.teacher_id
		JOIN users s ON s.id = ts.student_id
		WHERE ts.teacher_id = $1 AND ts.student_id = $2 AND ts.status = 'active'
			AND t.role = 'teacher' AND t.status = 'active' AND s.role = 'student' AND s.status = 'active'
			AND s.telegram_id IS NOT NULL AND s.telegram_reminders`, teacherID, studentID).Scan(&telegramID)
	if err != nil {
		return 0, userDBError("get student Telegram reminder recipient", err)
	}
	return telegramID, nil
}
