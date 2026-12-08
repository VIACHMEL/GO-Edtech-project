package carddata

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
)

type Service struct {
	store *db.DB
}

func NewService(store *db.DB) *Service {
	return &Service{store: store}
}

func (s *Service) GetMyCard(ctx context.Context, teacherID int64) (*CardDTO, error) {
	card, err := s.store.GetOrCreateTeacherCard(ctx, teacherID)
	if err != nil {
		return nil, err
	}
	return toCardDTO(card), nil
}

func (s *Service) SaveDraft(ctx context.Context, teacherID int64, req SaveCardRequest) (*CardDTO, error) {
	if err := validateSaveRequest(req); err != nil {
		return nil, err
	}
	content := buildContent(req)
	card, err := s.store.SaveCardDraft(ctx, teacherID, req.ExpectedRevision, content)
	if errors.Is(err, db.ErrCardRevisionStale) {
		return nil, db.ErrConflict
	}
	if err != nil {
		return nil, err
	}
	return toCardDTO(card), nil
}

func (s *Service) Publish(ctx context.Context, user *db.User) (*CardDTO, error) {
	card, err := s.store.GetOrCreateTeacherCard(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	if card.Slug == nil {
		if err := s.assignFirstSlug(ctx, user); err != nil {
			return nil, err
		}
	}
	updated, err := s.store.PublishCard(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	return toCardDTO(updated), nil
}

func (s *Service) Unpublish(ctx context.Context, teacherID int64) (*CardDTO, error) {
	card, err := s.store.UnpublishCard(ctx, teacherID)
	if errors.Is(err, db.ErrCardNotFound) {
		return nil, db.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return toCardDTO(card), nil
}

func (s *Service) Delete(ctx context.Context, teacherID int64) error {
	return s.store.DeleteCard(ctx, teacherID)
}

func (s *Service) GetPublic(ctx context.Context, slug string) (*PublicCardDTO, error) {
	card, err := s.store.GetPublicCard(ctx, slug)
	if errors.Is(err, db.ErrPublicCardNotFound) {
		return nil, db.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return toPublicCardDTO(card), nil
}

func (s *Service) assignFirstSlug(ctx context.Context, user *db.User) error {
	base := slugBaseFromEmail(user.Email)
	for _, slug := range slugCandidates(base) {
		if len(slug) == 0 || len(slug) > SlugMaxLen {
			continue
		}
		err := s.store.SetCardSlug(ctx, user.ID, slug)
		if err == nil {
			return nil
		}
		if !errors.Is(err, db.ErrSlugTaken) {
			return err
		}
	}
	return db.ErrConflict
}

func slugCandidates(base string) []string {
	out := make([]string, 0, MaxSlugTries+1)
	if base != "" {
		out = append(out, base)
	}
	for i := 0; i < MaxSlugTries; i++ {
		if base != "" {
			out = append(out, base+"-"+randomSlugSuffix())
		} else {
			out = append(out, randomSlugSuffix())
		}
	}
	return out
}

func validateSaveRequest(req SaveCardRequest) error {
	if !ValidPalettes[req.Theme.Palette] {
		return db.ErrValidation
	}
	if !ValidFonts[req.Theme.Font] {
		return db.ErrValidation
	}
	if len(req.Blocks) > MaxBlocksPerCard {
		return db.ErrValidation
	}
	for _, block := range req.Blocks {
		if err := validateBlock(block); err != nil {
			return err
		}
	}
	return nil
}

func validateBlock(block BlockDTO) error {
	if block.ID == "" || len(block.ID) > MaxBlockIDLen {
		return db.ErrValidation
	}
	if !ValidBlockTypes[block.Type] {
		return db.ErrValidation
	}
	var data map[string]any
	if err := json.Unmarshal(block.Data, &data); err != nil {
		return db.ErrValidation
	}
	if v, ok := data[BlockFieldTitle].(string); ok && len(v) > MaxBlockTitleLen {
		return db.ErrValidation
	}
	if v, ok := data[BlockFieldText].(string); ok && len(v) > MaxBlockTextLen {
		return db.ErrValidation
	}
	return nil
}

func buildContent(req SaveCardRequest) db.CardContent {
	blocks := make([]db.CardBlock, len(req.Blocks))
	for i, b := range req.Blocks {
		blocks[i] = db.CardBlock{ID: b.ID, Type: b.Type, Data: b.Data}
	}
	return db.CardContent{
		Blocks: blocks,
		Theme:  db.CardTheme{Palette: req.Theme.Palette, Font: req.Theme.Font},
	}
}

func toCardDTO(card *db.Card) *CardDTO {
	return &CardDTO{
		Slug:              slugOrEmpty(card.Slug),
		Status:            card.Status,
		Revision:          card.Revision,
		PublishedRevision: card.PublishedRevision,
		Blocks:            toBlockDTOs(card.DraftContent.Blocks),
		Theme:             toThemeDTO(card.DraftContent.Theme),
	}
}

func toPublicCardDTO(card *db.Card) *PublicCardDTO {
	content := card.DraftContent
	if card.PublishedContent != nil {
		content = *card.PublishedContent
	}
	return &PublicCardDTO{
		Slug:   slugOrEmpty(card.Slug),
		Blocks: toBlockDTOs(content.Blocks),
		Theme:  toThemeDTO(content.Theme),
	}
}

func toBlockDTOs(src []db.CardBlock) []BlockDTO {
	out := make([]BlockDTO, len(src))
	for i, b := range src {
		out[i] = BlockDTO{ID: b.ID, Type: b.Type, Data: b.Data}
	}
	return out
}

func toThemeDTO(t db.CardTheme) ThemeDTO {
	palette := t.Palette
	if !ValidPalettes[palette] {
		palette = DefaultPalette
	}
	font := t.Font
	if !ValidFonts[font] {
		font = DefaultFont
	}
	return ThemeDTO{Palette: palette, Font: font}
}

func slugOrEmpty(slug *string) string {
	if slug == nil {
		return ""
	}
	return *slug
}

var _ = fmt.Sprintf // placeholder to keep import used if extended