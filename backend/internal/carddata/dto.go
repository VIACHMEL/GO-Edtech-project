package carddata

import "encoding/json"

type CardDTO struct {
	Slug              string     `json:"slug"`
	Status            string     `json:"status"`
	Revision          int64      `json:"revision"`
	PublishedRevision *int64     `json:"published_revision,omitempty"`
	Blocks            []BlockDTO `json:"blocks"`
	Theme             ThemeDTO   `json:"theme"`
}

type PublicCardDTO struct {
	Slug   string     `json:"slug"`
	Blocks []BlockDTO `json:"blocks"`
	Theme  ThemeDTO   `json:"theme"`
}

type BlockDTO struct {
	ID   string          `json:"id"`
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}

type ThemeDTO struct {
	Palette string `json:"palette"`
	Font    string `json:"font"`
}

type SaveCardRequest struct {
	ExpectedRevision int64      `json:"expected_revision"`
	Blocks           []BlockDTO `json:"blocks"`
	Theme            ThemeDTO   `json:"theme"`
}