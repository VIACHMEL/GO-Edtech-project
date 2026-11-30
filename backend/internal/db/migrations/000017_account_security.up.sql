ALTER TABLE users
    ADD COLUMN username TEXT CHECK (username ~ '^[a-z0-9][a-z0-9_.-]{2,31}$'),
    ADD COLUMN telegram_id BIGINT CHECK (telegram_id > 0),
    ADD COLUMN telegram_username TEXT,
    ADD COLUMN telegram_reminders BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN auth_version BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN password_reset_hash TEXT,
    ADD COLUMN password_reset_expires_at TIMESTAMPTZ,
    ADD COLUMN password_reset_requested_at TIMESTAMPTZ,
    ADD CHECK (telegram_id IS NOT NULL OR (telegram_username IS NULL AND NOT telegram_reminders));

CREATE UNIQUE INDEX idx_users_username ON users (username) WHERE username IS NOT NULL;
CREATE UNIQUE INDEX idx_users_telegram_id ON users (telegram_id) WHERE telegram_id IS NOT NULL;
CREATE UNIQUE INDEX idx_users_password_reset_hash ON users (password_reset_hash) WHERE password_reset_hash IS NOT NULL;

CREATE TABLE telegram_auth_proofs (
    hash BYTEA PRIMARY KEY CHECK (octet_length(hash) = 32),
    expires_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX idx_telegram_auth_proofs_expiry ON telegram_auth_proofs (expires_at);
