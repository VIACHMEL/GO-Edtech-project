package db

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const userPublicColumns = `id, email, name, role, grade, status, created_at, updated_at, avatar`
const userCredentialColumns = `id, email, password_hash, role, status, auth_version`

var usernamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{2,31}$`)

func scanPublicUser(row pgx.Row, additional ...any) (*User, error) {
	var u User
	fields := []any{&u.ID, &u.Email, &u.Name, &u.Role, &u.Grade, &u.Status, &u.CreatedAt, &u.UpdatedAt, &u.Avatar}
	err := row.Scan(append(fields, additional...)...)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func userDBError(action string, err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505": // unique_violation
			return fmt.Errorf("%w: %s", ErrConflict, action)
		case "23503", "23514", "23502": // foreign_key, check, not_null
			return fmt.Errorf("%w: %s", ErrValidation, action)
		}
	}
	return fmt.Errorf("%s: %w", action, err)
}

func normalizeUserEmail(value string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(value))
	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed.Address != email {
		return "", fmt.Errorf("%w: invalid email", ErrValidation)
	}
	return email, nil
}

func NormalizeUsername(value string) (string, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	if !usernamePattern.MatchString(value) {
		return "", fmt.Errorf("%w: invalid username", ErrValidation)
	}
	return value, nil
}

func legacyUsername(email string) string {
	name, found := strings.CutSuffix(email, "@local.test")
	if !found || strings.Contains(name, "@") {
		return ""
	}
	return name
}

func validateNewUser(input NewUser) (NewUser, error) {
	var err error
	input.Email, err = normalizeUserEmail(input.Email)
	if err != nil {
		return input, err
	}
	if input.Username != "" {
		input.Username, err = NormalizeUsername(input.Username)
		if err != nil {
			return input, err
		}
	}
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" || strings.TrimSpace(input.PasswordHash) == "" {
		return input, fmt.Errorf("%w: name and password hash are required", ErrValidation)
	}
	if input.Role != "student" && input.Role != "teacher" {
		return input, fmt.Errorf("%w: role must be student or teacher", ErrValidation)
	}
	if input.Role != "student" && input.Grade != nil {
		return input, fmt.Errorf("%w: grade is only for students", ErrValidation)
	}
	if input.Grade != nil && (*input.Grade < 1 || *input.Grade > 12) {
		return input, fmt.Errorf("%w: grade must be 1..12", ErrValidation)
	}
	return input, nil
}

// CreateUser inserts a new account and returns its public profile.
func (db *DB) CreateUser(ctx context.Context, input NewUser) (*User, error) {
	tx, err := db.Pool.Begin(ctx)
	if err != nil {
		return nil, userDBError("begin create user", err)
	}
	defer tx.Rollback(ctx)
	user, err := insertUser(ctx, tx, input)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, userDBError("commit create user", err)
	}
	return user, nil
}

func insertUser(ctx context.Context, tx pgx.Tx, input NewUser) (*User, error) {
	input, err := validateNewUser(input)
	if err != nil {
		return nil, err
	}
	alias := legacyUsername(input.Email)
	if alias != "" || input.Username != "" {
		if err := ensureUsernameAvailable(ctx, tx, 0, input.Username, alias); err != nil {
			return nil, err
		}
	}
	query := `INSERT INTO users (email, password_hash, name, role, grade, username)
		VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''))
		RETURNING ` + userPublicColumns
	user, err := scanPublicUser(tx.QueryRow(ctx, query,
		input.Email, input.PasswordHash, input.Name, input.Role, input.Grade, input.Username))
	if err != nil {
		return nil, userDBError("create user", err)
	}
	return user, nil
}

// A legacy alias and an explicit username share one namespace. Serialize their
// writes so concurrent signups and renames cannot reserve the same login.
func ensureUsernameAvailable(ctx context.Context, tx pgx.Tx, id int64, username, alias string) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(651421832, 1)`); err != nil {
		return userDBError("lock username namespace", err)
	}
	var exists bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (
		SELECT FROM users WHERE id <> $1 AND (
			username IN (NULLIF($2::text, ''), NULLIF($3::text, ''))
			OR lower(email) = NULLIF($2::text, '') || '@local.test'
			OR lower(email) = NULLIF($3::text, '') || '@local.test')
	)`, id, username, alias).Scan(&exists)
	if err != nil {
		return userDBError("check username availability", err)
	}
	if exists {
		return ErrConflict
	}
	return nil
}

// GetUser never returns password_hash.
func (db *DB) GetUser(ctx context.Context, id int64) (*User, error) {
	query := `SELECT ` + userPublicColumns + `, auth_version FROM users WHERE id = $1`
	var authVersion int64
	user, err := scanPublicUser(db.Pool.QueryRow(ctx, query, id), &authVersion)
	if err != nil {
		return nil, userDBError("get user", err)
	}
	user.AuthVersion = authVersion
	return user, nil
}

// GetUserByEmail is only for the authentication service.
func (db *DB) GetUserByEmail(ctx context.Context, value string) (*UserCredentials, error) {
	email, err := normalizeUserEmail(value)
	if err != nil {
		return nil, err
	}
	query := `SELECT ` + userCredentialColumns + ` FROM users WHERE lower(email) = $1`
	return scanCredentials("get user by email", db.Pool.QueryRow(ctx, query, email))
}

// GetUserForLogin accepts email, real usernames, and the historical local alias.
func (db *DB) GetUserForLogin(ctx context.Context, value string) (*UserCredentials, error) {
	login := strings.ToLower(strings.TrimSpace(value))
	if strings.Contains(login, "@") {
		return db.GetUserByEmail(ctx, login)
	}
	if login == "" || len(login) > 254 || strings.ContainsRune(login, 0) {
		return nil, ErrValidation
	}
	query := `SELECT ` + userCredentialColumns + `
		FROM users WHERE username = $1 OR lower(email) = $1 || '@local.test'`
	return scanCredentials("get user by login", db.Pool.QueryRow(ctx, query, login))
}

func (db *DB) GetUserCredentials(ctx context.Context, id int64) (*UserCredentials, error) {
	query := `SELECT ` + userCredentialColumns + ` FROM users WHERE id = $1`
	return scanCredentials("get user credentials", db.Pool.QueryRow(ctx, query, id))
}

func scanCredentials(action string, row pgx.Row) (*UserCredentials, error) {
	var credentials UserCredentials
	err := row.Scan(
		&credentials.ID, &credentials.Email, &credentials.PasswordHash,
		&credentials.Role, &credentials.Status, &credentials.AuthVersion)
	if err != nil {
		return nil, userDBError(action, err)
	}
	return &credentials, nil
}

// UpdateUserProfile changes only safe profile fields, not roles or password hashes.
func (db *DB) UpdateUserProfile(ctx context.Context, id int64, name string, grade *int16) (*User, error) {
	return db.updateUserProfile(ctx, id, name, grade, true)
}

func (db *DB) UpdateUserName(ctx context.Context, id int64, name string) (*User, error) {
	return db.updateUserProfile(ctx, id, name, nil, false)
}

func (db *DB) updateUserProfile(ctx context.Context, id int64, name string, grade *int16, updateGrade bool) (*User, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("%w: name is required", ErrValidation)
	}
	if grade != nil && (*grade < 1 || *grade > 12) {
		return nil, fmt.Errorf("%w: grade must be 1..12", ErrValidation)
	}
	query := `UPDATE users SET name = $2, grade = CASE WHEN $4 THEN $3::smallint ELSE grade END, updated_at = NOW()
		WHERE id = $1 AND (role = 'student' OR $3::smallint IS NULL)
		RETURNING ` + userPublicColumns
	user, err := scanPublicUser(db.Pool.QueryRow(ctx, query, id, name, grade, updateGrade))
	if err != nil {
		return nil, userDBError("update user", err)
	}
	return user, nil
}

// DisableUser is soft deletion; foreign keys remain valid.
func (db *DB) DisableUser(ctx context.Context, id int64) error {
	const query = `UPDATE users SET status = 'disabled', updated_at = NOW() WHERE id = $1`
	tag, err := db.Pool.Exec(ctx, query, id)
	if err != nil {
		return userDBError("disable user", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
