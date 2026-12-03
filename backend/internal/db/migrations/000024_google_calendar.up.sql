CREATE TABLE google_calendar_connections (
    teacher_id BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    id UUID NOT NULL DEFAULT gen_random_uuid(),
    credential BYTEA NOT NULL
);

CREATE TABLE google_calendar_oauth (
    teacher_id BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    state_hash BYTEA NOT NULL,
    verifier BYTEA NOT NULL,
    claimed BOOLEAN NOT NULL DEFAULT false,
    expires_at TIMESTAMPTZ NOT NULL DEFAULT now() + interval '10 minutes'
);

CREATE TABLE google_calendar_exports (
    teacher_id BIGINT NOT NULL REFERENCES google_calendar_connections(teacher_id) ON DELETE CASCADE,
    lesson_id BIGINT NOT NULL REFERENCES lessons(id) ON DELETE CASCADE,
    synced_revision BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (teacher_id, lesson_id)
);
