CREATE TABLE login_sessions (
    token_hash bytea PRIMARY KEY CHECK (octet_length(token_hash) = 32),
    user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    auth_version bigint NOT NULL,
    admin boolean NOT NULL,
    expires_at timestamptz NOT NULL
);
CREATE INDEX login_sessions_expiry ON login_sessions(expires_at);
CREATE INDEX login_sessions_user ON login_sessions(user_id);

ALTER TABLE task_versions ADD COLUMN search_text text GENERATED ALWAYS AS
    (lower(regexp_replace(condition_html, '<[^>]+>', ' ', 'g'))) STORED;
