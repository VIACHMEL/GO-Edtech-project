package db

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

var ErrAdminAccountChange = errors.New("administrator account change forbidden")

// CreateAdmin is reserved for the server's operator command.
func (db *DB) CreateAdmin(ctx context.Context, address, passwordHash string) error {
	email, err := normalizeUserEmail(address)
	if err != nil {
		return err
	}
	_, err = db.Pool.Exec(ctx, `INSERT INTO users (email, password_hash, name, role)
		VALUES ($1, $2, 'Администратор', 'admin')`, email, passwordHash)
	if err != nil {
		return userDBError("create administrator", err)
	}
	return nil
}

type AdminUser struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	Username  string    `json:"username"`
	Role      string    `json:"role"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

func (db *DB) AdminUserCounts(ctx context.Context) (map[string]int, map[string]int, error) {
	rows, err := db.Pool.Query(ctx, "SELECT role, count(*), count(*) FILTER (WHERE status='active') FROM users WHERE deleted_at IS NULL GROUP BY role")
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	counts := map[string]int{"admin": 0, "teacher": 0, "student": 0}
	active := map[string]int{"admin": 0, "teacher": 0, "student": 0}
	for rows.Next() {
		var role string
		var count, enabled int
		if err := rows.Scan(&role, &count, &enabled); err != nil {
			return nil, nil, err
		}
		counts[role] = count
		active[role] = enabled
	}
	return counts, active, rows.Err()
}

func (db *DB) AdminUsers(ctx context.Context, query, role, status string, before int64, limit int) ([]AdminUser, error) {
	rows, err := db.Pool.Query(ctx, `SELECT id, name, email, coalesce(username, ''), role, status, created_at
		FROM users
		WHERE deleted_at IS NULL
		  AND ($1 = '' OR strpos(lower(name || ' ' || email || ' ' || coalesce(username, '')), lower($1)) > 0)
		  AND ($2 = '' OR role = $2) AND ($3 = '' OR status = $3) AND ($4 = 0 OR id < $4)
		ORDER BY id DESC LIMIT $5`, query, role, status, before, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	users := make([]AdminUser, 0)
	for rows.Next() {
		var user AdminUser
		if err := rows.Scan(&user.ID, &user.Name, &user.Email, &user.Username, &user.Role, &user.Status, &user.CreatedAt); err != nil {
			return nil, err
		}
		users = append(users, user)
	}
	return users, rows.Err()
}

func (db *DB) AdminUser(ctx context.Context, id int64) (AdminUser, error) {
	var user AdminUser
	err := db.Pool.QueryRow(ctx, `SELECT id, name, email, coalesce(username, ''), role, status, created_at
		FROM users WHERE id=$1 AND deleted_at IS NULL`, id).Scan(&user.ID, &user.Name, &user.Email, &user.Username, &user.Role, &user.Status, &user.CreatedAt)
	if err != nil {
		return user, userDBError("read administrator user card", err)
	}
	return user, nil
}

const anotherActiveAdminSQL = "SELECT EXISTS(SELECT 1 FROM users WHERE role='admin' AND status='active' AND id<>$1)"

func (db *DB) HasAnotherActiveAdmin(ctx context.Context, id int64) (bool, error) {
	var exists bool
	err := db.Pool.QueryRow(ctx, anotherActiveAdminSQL, id).Scan(&exists)
	return exists, err
}

// ChangeAdminAccount serializes administrator actions and verifies the actor
// again inside the transaction. Deleted users keep only a disabled reference
// for historical records that depend on the user ID.
func (db *DB) ChangeAdminAccount(ctx context.Context, actor, target, authVersion int64, action string) error {
	return db.withAdminAccountChange(ctx, actor, authVersion, func(tx pgx.Tx) error {
		return changeAdminAccount(ctx, tx, actor, target, action)
	})
}

// ReplaceUserPasswordAsAdmin invalidates the target's sessions and outstanding
// password recovery requests in the same transaction that stores the new hash.
func (db *DB) ReplaceUserPasswordAsAdmin(ctx context.Context, actor, target, authVersion int64, passwordHash string) error {
	return db.withAdminAccountChange(ctx, actor, authVersion, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE users SET password_hash=$2, auth_version=auth_version+1, updated_at=now(),
			password_reset_hash=NULL, password_reset_expires_at=NULL, password_reset_requested_at=NULL
			WHERE id=$1 AND deleted_at IS NULL`, target, passwordHash)
		if err != nil {
			return userDBError("replace user password as administrator", err)
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
}

func (db *DB) withAdminAccountChange(ctx context.Context, actor, authVersion int64, change func(pgx.Tx) error) error {
	tx, err := db.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(651421832, 2)"); err != nil {
		return err
	}
	var actorID int64
	err = tx.QueryRow(ctx, `SELECT id FROM users WHERE id=$1 AND role='admin' AND status='active'
		AND auth_version=$2 FOR UPDATE`, actor, authVersion).Scan(&actorID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrAdminAccountChange
	}
	if err != nil {
		return err
	}
	if err := change(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func changeAdminAccount(ctx context.Context, tx pgx.Tx, actor, target int64, action string) error {
	if actor == target && (action == "freeze" || action == "delete") {
		var other bool
		if err := tx.QueryRow(ctx, anotherActiveAdminSQL, actor).Scan(&other); err != nil {
			return err
		}
		if !other {
			return ErrAdminAccountChange
		}
	}
	var status string
	if err := tx.QueryRow(ctx, `SELECT status FROM users WHERE id=$1 AND deleted_at IS NULL FOR UPDATE`, target).Scan(&status); err != nil {
		return userDBError("lock administrator target", err)
	}
	var err error
	switch action {
	case "activate", "freeze":
		next := "active"
		if action == "freeze" {
			next = "disabled"
		}
		if status != next {
			_, err = tx.Exec(ctx, `UPDATE users SET status=$2, auth_version=auth_version+1, updated_at=now(),
				password_reset_hash=NULL, password_reset_expires_at=NULL, password_reset_requested_at=NULL WHERE id=$1`, target, next)
		}
	case "delete":
		_, err = tx.Exec(ctx, `UPDATE users SET status='disabled', auth_version=auth_version+1,
			deleted_at=now(), avatar=0, avatar_image=NULL, updated_at=now(), email=gen_random_uuid()::text || '@deleted.invalid',
			name='Удалённый пользователь', password_hash='!', grade=NULL, username=NULL,
			telegram_id=NULL, telegram_username=NULL, telegram_reminders=false, telegram_login_enabled=false,
			password_reset_hash=NULL, password_reset_expires_at=NULL, password_reset_requested_at=NULL WHERE id=$1`, target)
		if err == nil {
			_, err = tx.Exec(ctx, "DELETE FROM google_calendar_oauth WHERE teacher_id=$1", target)
		}
		if err == nil {
			_, err = tx.Exec(ctx, "DELETE FROM google_calendar_connections WHERE teacher_id=$1", target)
		}
	default:
		return ErrValidation
	}
	if err != nil {
		return userDBError("change administrator target", err)
	}
	return nil
}
