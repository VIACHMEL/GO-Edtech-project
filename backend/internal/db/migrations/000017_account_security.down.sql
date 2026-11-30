DROP TABLE telegram_auth_proofs;

ALTER TABLE users
    DROP COLUMN password_reset_requested_at,
    DROP COLUMN password_reset_expires_at,
    DROP COLUMN password_reset_hash,
    DROP COLUMN auth_version,
    DROP COLUMN telegram_reminders,
    DROP COLUMN telegram_username,
    DROP COLUMN telegram_id,
    DROP COLUMN username;
