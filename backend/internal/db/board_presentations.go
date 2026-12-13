package db

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"path"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

const (
	BoardPresentationFileLimit   = 10 << 20
	BoardPresentationSlideLimit  = 30
	BoardPresentationRasterLimit = 40 << 20
	presentationBackground       = "pptx-slide-background"
	PresentationSlides           = "slides"
	PresentationContinuous       = "continuous"
)

var ErrBoardPresentationForbidden = errors.New("teacher required to attach a presentation")

type BoardPresentationSlide struct {
	Number  int    `json:"number"`
	BoardID int64  `json:"board_id"`
	Path    string `json:"ws_path"`
}

type BoardPresentation struct {
	Layout        string                   `json:"layout"`
	SlideCount    int                      `json:"slide_count"`
	Filename      string                   `json:"filename"`
	SelectedSlide int                      `json:"selected_slide"`
	Slides        []BoardPresentationSlide `json:"slides"`
}

type BoardPresentationState struct {
	Presentation *BoardPresentation `json:"presentation"`
	CanEdit      bool               `json:"can_edit"`
	CanUpload    bool               `json:"can_upload"`
}

type boardDisplayQuery interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func boardPresentationState(ctx context.Context, conn boardDisplayQuery, actor, boardID int64) (BoardPresentationState, error) {
	var state BoardPresentationState
	query := `SELECT (` + boardCanEdit + `), (` + boardCanEdit + ` AND a.assigned_by=$2 AND deck.board_id IS NULL),
		CASE WHEN deck.board_id IS NOT NULL THEN jsonb_build_object(
			'filename', deck.filename, 'selected_slide', deck.selected_slide,
			'slide_count', (SELECT child.snapshot->0->'customData'->'presentationPages'
				FROM boards child WHERE child.presentation_parent_id=b.id ORDER BY child.id LIMIT 1),
			'slides', (SELECT jsonb_agg(jsonb_build_object('number', link.slide_number,
				'board_id', child.id, 'ws_path', '/ws/boards/' || child.id) ORDER BY link.slide_number)
			FROM boards child JOIN board_links link ON link.board_id=child.id
			WHERE child.presentation_parent_id=b.id))
		END` + boardReadAccess + `
		LEFT JOIN board_presentations deck ON deck.board_id=b.id` + boardReadFilter + ` AND l.slide_number IS NULL`
	err := conn.QueryRow(ctx, query, boardID, actor).Scan(&state.CanEdit, &state.CanUpload, &state.Presentation)
	if deck := state.Presentation; deck != nil {
		// A continuous import has one board; the immutable first background
		// records how many pages it contains. Existing slide boards have no marker.
		if deck.SlideCount > 0 {
			deck.Layout = PresentationContinuous
		} else {
			deck.Layout = PresentationSlides
			deck.SlideCount = len(deck.Slides)
		}
	}
	return state, worksheetError(err)
}

func (db *DB) GetBoardPresentation(ctx context.Context, actor, boardID int64) (BoardPresentationState, error) {
	return boardPresentationState(ctx, db.Pool, actor, boardID)
}

func (db *DB) GetBoardPresentationOriginal(ctx context.Context, actor, boardID int64) (string, []byte, error) {
	var filename string
	var data []byte
	err := db.Pool.QueryRow(ctx, `SELECT deck.filename,deck.original`+boardReadAccess+`
		JOIN board_presentations deck ON deck.board_id=b.id`+boardReadFilter+` AND l.slide_number IS NULL`,
		boardID, actor).Scan(&filename, &data)
	return filename, data, worksheetError(err)
}

func ValidBoardPresentationFilename(filename string) bool {
	return utf8.ValidString(filename) && utf8.RuneCountInString(filename) <= 180 &&
		len(strings.TrimSuffix(filename, path.Ext(filename))) > 0 &&
		strings.TrimSpace(filename) == filename && strings.EqualFold(path.Ext(filename), ".pptx") &&
		!strings.ContainsAny(filename, `/\:`) && !strings.ContainsFunc(filename, unicode.IsControl)
}

type presentationPage struct {
	id, mime string
	element  map[string]any
}

func presentationPages(slides [][]byte, continuous bool) ([]presentationPage, error) {
	var total, y int
	pages := make([]presentationPage, len(slides))
	for index, data := range slides {
		total += len(data)
		if total > BoardPresentationRasterLimit {
			return nil, ErrBoardFileLimit
		}
		id, order := presentationBackground, "a0"
		if continuous && index > 0 {
			id += "-" + strconv.Itoa(index+1)
			// Excalidraw uses fractional indices: a0…a9, aA…aZ.
			order = "a" + string("0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"[index])
		}
		mime := "image/png"
		if bytes.HasPrefix(data, []byte{0xff, 0xd8}) {
			mime = "image/jpeg"
		}
		if err := validateBoardFile(id, mime, data); err != nil {
			return nil, err
		}
		raster, _, err := image.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, ErrValidation
		}
		bounds := raster.Bounds()
		element := map[string]any{
			"id": id, "fileId": id, "type": "image",
			"x": 0, "y": y, "width": bounds.Dx(), "height": bounds.Dy(), "angle": 0,
			"strokeColor": "transparent", "backgroundColor": "transparent", "fillStyle": "solid",
			"strokeWidth": 1, "strokeStyle": "solid", "roughness": 0, "opacity": 100,
			"index": order, "seed": 1, "version": 1, "versionNonce": 1, "updated": 0,
			"groupIds": []string{}, "scale": []int{1, 1}, "crop": nil, "frameId": nil, "roundness": nil,
			"boundElements": nil, "link": nil, "status": "saved", "isDeleted": false, "locked": true,
		}
		if continuous {
			if index == 0 {
				element["customData"] = map[string]int{"presentationPages": len(slides)}
			}
			y += bounds.Dy() + 48
			if y > boardCoordinateLimit {
				return nil, ErrValidation
			}
		}
		pages[index] = presentationPage{id: id, mime: mime, element: element}
	}
	return pages, nil
}

func (db *DB) AttachBoardPresentation(ctx context.Context, actor, boardID int64, filename string, original []byte, slides [][]byte, layout string) (BoardPresentationState, error) {
	if !ValidBoardPresentationFilename(filename) || len(original) == 0 || len(original) > BoardPresentationFileLimit ||
		len(slides) == 0 || len(slides) > BoardPresentationSlideLimit ||
		(layout != PresentationSlides && layout != PresentationContinuous) {
		return BoardPresentationState{}, ErrValidation
	}
	continuous := layout == PresentationContinuous
	pages, err := presentationPages(slides, continuous)
	if err != nil {
		return BoardPresentationState{}, err
	}
	var result BoardPresentationState
	err = db.learningTx(ctx, actor, "", func(tx pgx.Tx) error {
		editable, err := lockBoardAttempt(ctx, tx, actor, boardID)
		if err != nil {
			return err
		}
		state, err := boardPresentationState(ctx, tx, actor, boardID)
		if err != nil {
			return err
		}
		if !editable || state.Presentation != nil {
			return ErrConflict
		}
		if !state.CanUpload {
			return ErrBoardPresentationForbidden
		}
		_, err = tx.Exec(ctx, "INSERT INTO board_presentations(board_id,filename,original) VALUES($1,$2,$3)",
			boardID, filename, original)
		if err != nil {
			return err
		}
		// Keep the entire scene and its private files in one transaction. The
		// normal board's snapshot and all existing annotations remain untouched.
		stride := 1
		if continuous {
			stride = len(pages)
		}
		for index := 0; index < len(pages); index += stride {
			elements := make([]map[string]any, stride)
			for i, page := range pages[index : index+stride] {
				elements[i] = page.element
			}
			snapshot, err := json.Marshal(elements)
			if err != nil || len(snapshot) > BoardMessageLimit {
				return ErrValidation
			}
			var childID int64
			err = tx.QueryRow(ctx, `WITH child AS (
				INSERT INTO boards(owner_id,snapshot,presentation_parent_id)
				SELECT owner_id,$2,$1 FROM boards WHERE id=$1 RETURNING id
			)
			INSERT INTO board_links(board_id,attempt_id,worksheet_id,worksheet_item_id,slide_number)
			SELECT child.id,p.attempt_id,p.worksheet_id,p.worksheet_item_id,$3
			FROM child CROSS JOIN board_links p WHERE p.board_id=$1
			RETURNING board_id`, boardID, snapshot, index+1).Scan(&childID)
			if err != nil {
				return err
			}
			for offset, page := range pages[index : index+stride] {
				_, err = tx.Exec(ctx, `INSERT INTO board_files(board_id,file_id,mime,content)
				   VALUES($1,$2,$3,$4)`, childID, page.id, page.mime, slides[index+offset])
				if err != nil {
					return err
				}
			}
		}
		result, err = boardPresentationState(ctx, tx, actor, boardID)
		return err
	})
	return result, err
}

func (db *DB) SelectBoardPresentationSlide(ctx context.Context, actor, boardID int64, number int) (BoardPresentationState, error) {
	if number < 1 || number > BoardPresentationSlideLimit {
		return BoardPresentationState{}, ErrValidation
	}
	var result BoardPresentationState
	err := db.learningTx(ctx, actor, "", func(tx pgx.Tx) error {
		editable, err := lockBoardAttempt(ctx, tx, actor, boardID)
		if err != nil {
			return err
		}
		if !editable {
			return ErrAttemptLocked
		}
		state, err := boardPresentationState(ctx, tx, actor, boardID)
		if err != nil {
			return err
		}
		if state.Presentation == nil {
			return ErrNotFound
		}
		if number > len(state.Presentation.Slides) {
			return ErrValidation
		}
		_, err = tx.Exec(ctx, "UPDATE board_presentations SET selected_slide=$2 WHERE board_id=$1", boardID, number)
		if err != nil {
			return err
		}
		state.Presentation.SelectedSlide = number
		result = state
		return nil
	})
	return result, err
}
