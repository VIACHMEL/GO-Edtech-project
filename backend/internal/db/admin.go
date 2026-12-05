package db

import (
	"context"
	"time"
)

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

func (db *DB) AdminUserCounts(ctx context.Context) (map[string]int, error) {
	rows, err := db.Pool.Query(ctx, "SELECT role, count(*) FROM users GROUP BY role")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	counts := map[string]int{"admin": 0, "teacher": 0, "student": 0}
	for rows.Next() {
		var role string
		var count int
		if err := rows.Scan(&role, &count); err != nil {
			return nil, err
		}
		counts[role] = count
	}
	return counts, rows.Err()
}

func (db *DB) AdminUsers(ctx context.Context, query, role, status string, before int64, limit int) ([]AdminUser, error) {
	rows, err := db.Pool.Query(ctx, `SELECT id, name, email, coalesce(username, ''), role, status, created_at
		FROM users
		WHERE ($1 = '' OR strpos(lower(name || ' ' || email || ' ' || coalesce(username, '')), lower($1)) > 0)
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
		FROM users WHERE id=$1`, id).Scan(&user.ID, &user.Name, &user.Email, &user.Username, &user.Role, &user.Status, &user.CreatedAt)
	if err != nil {
		return user, userDBError("read administrator user card", err)
	}
	return user, nil
}
