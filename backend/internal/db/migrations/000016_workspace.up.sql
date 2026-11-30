CREATE TABLE teacher_workspace_items (
    id BIGSERIAL PRIMARY KEY,
    teacher_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind TEXT NOT NULL CHECK (kind IN ('note', 'document', 'table', 'file')),
    title TEXT NOT NULL CHECK (char_length(title) BETWEEN 1 AND 150),
    content JSONB,
    file_name TEXT,
    file_mime TEXT,
    file_data BYTEA,
    file_size INTEGER GENERATED ALWAYS AS (octet_length(file_data)) STORED,
    revision BIGINT NOT NULL DEFAULT 1 CHECK (revision > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CHECK (
        (kind = 'file' AND content IS NULL
         AND file_name IS NOT NULL AND char_length(file_name) BETWEEN 1 AND 200
         AND file_mime IS NOT NULL AND file_mime IN ('application/pdf', 'image/jpeg', 'image/png')
         AND file_data IS NOT NULL AND file_size BETWEEN 1 AND 5242880)
        OR
        (kind <> 'file' AND content IS NOT NULL AND jsonb_typeof(content) = 'object'
         AND file_name IS NULL AND file_mime IS NULL AND file_data IS NULL)
    )
);

CREATE INDEX idx_teacher_workspace_items_owner ON teacher_workspace_items (teacher_id, id DESC);
