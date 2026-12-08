CREATE TABLE teacher_cards (
    id                 BIGSERIAL PRIMARY KEY,
    teacher_id         BIGINT NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
    slug               TEXT UNIQUE,
    status             TEXT NOT NULL DEFAULT 'draft'
                       CHECK (status IN ('draft', 'published', 'unpublished')),
    draft_content      JSONB NOT NULL,
    published_content  JSONB,
    revision           BIGINT NOT NULL DEFAULT 1 CHECK (revision > 0),
    published_revision BIGINT,
    published_at       TIMESTAMPTZ,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_teacher_cards_slug ON teacher_cards(slug) WHERE slug IS NOT NULL;