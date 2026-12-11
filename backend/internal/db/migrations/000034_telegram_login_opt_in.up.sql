-- Notification recipients must not gain account access on upgrade.
ALTER TABLE users ADD COLUMN telegram_login_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    ADD CONSTRAINT users_telegram_login_linked CHECK (NOT telegram_login_enabled OR telegram_id IS NOT NULL);
