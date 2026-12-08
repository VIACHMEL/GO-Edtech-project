package db

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	CardStatusDraft       = "draft"
	CardStatusPublished   = "published"
	CardStatusUnpublished = "unpublished"
)

const defaultCardContentJSON = `{"blocks": [], "theme": {"palette": "light", "font": "sans"}}`

const cardColumns = `id, teacher_id, slug, status, draft_content, published_content,
	revision, published_revision, published_at, created_at, updated_at`

var (
	ErrCardNotFound       = errors.New("card not found")
	ErrSlugTaken          = errors.New("slug is already taken")
	ErrCardRevisionStale  = errors.New("card revision is stale")
	ErrPublicCardNotFound = errors.New("public card not found")
)

type CardBlock struct {
	ID   string          `json:"id"`
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}

type CardTheme struct {
	Palette string `json:"palette"`
	Font    string `json:"font"`
}

type CardContent struct {
	Blocks []CardBlock `json:"blocks"`
	Theme  CardTheme   `json:"theme"`
}

type Card struct {
	ID                int64
	TeacherID         int64
	Slug              *string
	Status            string
	DraftContent      CardContent
	PublishedContent  *CardContent
	Revision          int64
	PublishedRevision *int64
	PublishedAt       *time.Time
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

func (db *DB) GetTeacherCard(ctx context.Context, teacherID int64) (*Card, error) {
	row := db.Pool.QueryRow(ctx,
		`SELECT `+cardColumns+` FROM teacher_cards WHERE teacher_id = $1`, teacherID)
	card, err := scanCard(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrCardNotFound
	}
	return card, err
}

func (db *DB) GetOrCreateTeacherCard(ctx context.Context, teacherID int64) (*Card, error) {
	_, err := db.Pool.Exec(ctx,
		`INSERT INTO teacher_cards (teacher_id, draft_content)
		 VALUES ($1, $2::jsonb)
		 ON CONFLICT (teacher_id) DO NOTHING`,
		teacherID, defaultCardContentJSON)
	if err != nil {
		return nil, fmt.Errorf("ensure card: %w", err)
	}
	return db.GetTeacherCard(ctx, teacherID)
}

func (db *DB) SaveCardDraft(ctx context.Context, teacherID, expectedRevision int64, content CardContent) (*Card, error) {
	raw, err := json.Marshal(content)
	if err != nil {
		return nil, fmt.Errorf("marshal draft: %w", err)
	}
	row := db.Pool.QueryRow(ctx,
		`UPDATE teacher_cards
		    SET draft_content = $2::jsonb,
		        revision = revision + 1,
		        updated_at = NOW()
		  WHERE teacher_id = $1 AND revision = $3
		  RETURNING `+cardColumns,
		teacherID, raw, expectedRevision)
	card, err := scanCard(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrCardRevisionStale
	}
	return card, err
}

func (db *DB) SetCardSlug(ctx context.Context, teacherID int64, slug string) error {
	_, err := db.Pool.Exec(ctx,
		`UPDATE teacher_cards SET slug = $2 WHERE teacher_id = $1 AND slug IS NULL`,
		teacherID, slug)
	if isUniqueViolation(err) {
		return ErrSlugTaken
	}
	return err
}

func (db *DB) PublishCard(ctx context.Context, teacherID int64) (*Card, error) {
	row := db.Pool.QueryRow(ctx,
		`UPDATE teacher_cards
		    SET published_content = draft_content,
		        published_revision = revision,
		        published_at = NOW(),
		        status = $2,
		        updated_at = NOW()
		  WHERE teacher_id = $1
		  RETURNING `+cardColumns,
		teacherID, CardStatusPublished)
	return scanCard(row)
}

func (db *DB) UnpublishCard(ctx context.Context, teacherID int64) (*Card, error) {
	row := db.Pool.QueryRow(ctx,
		`UPDATE teacher_cards
		    SET status = $2,
		        published_content = NULL,
		        published_revision = NULL,
		        published_at = NULL,
		        updated_at = NOW()
		  WHERE teacher_id = $1
		  RETURNING `+cardColumns,
		teacherID, CardStatusUnpublished)
	card, err := scanCard(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrCardNotFound
	}
	return card, err
}

func (db *DB) DeleteCard(ctx context.Context, teacherID int64) error {
	_, err := db.Pool.Exec(ctx, `DELETE FROM teacher_cards WHERE teacher_id = $1`, teacherID)
	return err
}

func (db *DB) GetPublicCard(ctx context.Context, slug string) (*Card, error) {
	row := db.Pool.QueryRow(ctx,
		`SELECT `+cardColumns+`
		   FROM teacher_cards
		  WHERE slug = $1 AND status = $2 AND published_content IS NOT NULL`,
		slug, CardStatusPublished)
	card, err := scanCard(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrPublicCardNotFound
	}
	return card, err
}

func scanCard(row pgx.Row) (*Card, error) {
	var (
		c            Card
		draftRaw     []byte
		publishedRaw []byte
	)
	err := row.Scan(
		&c.ID, &c.TeacherID, &c.Slug, &c.Status,
		&draftRaw, &publishedRaw,
		&c.Revision, &c.PublishedRevision, &c.PublishedAt,
		&c.CreatedAt, &c.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(draftRaw, &c.DraftContent); err != nil {
		return nil, fmt.Errorf("unmarshal draft: %w", err)
	}
	if publishedRaw != nil {
		var pc CardContent
		if err := json.Unmarshal(publishedRaw, &pc); err != nil {
			return nil, fmt.Errorf("unmarshal published: %w", err)
		}
		c.PublishedContent = &pc
	}
	return &c, nil
}