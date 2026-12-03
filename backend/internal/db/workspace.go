package db

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"net/http"
	"path"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

const (
	WorkspaceFileLimit = 5 * 1024 * 1024
	workspaceTitleMax  = 150
	workspaceTextMax   = 30000
	workspaceRowsMax   = 40
	workspaceColsMax   = 10
	workspaceCellMax   = 250
)

var (
	ErrWorkspaceFileSize   = errors.New("db: workspace file size")
	ErrWorkspaceFileFormat = errors.New("db: workspace file format")
)

type WorkspaceContent struct {
	Text *string    `json:"text,omitempty"`
	Rows [][]string `json:"rows,omitempty"`
}

type WorkspaceInput struct {
	Kind             string           `json:"kind"`
	Title            string           `json:"title"`
	Content          WorkspaceContent `json:"content"`
	ExpectedRevision *int64           `json:"expected_revision,omitempty"`
}

type WorkspaceFile struct {
	Name string `json:"name"`
	MIME string `json:"mime"`
	Size int    `json:"size"`
}

type WorkspaceItem struct {
	ID        int64             `json:"id"`
	Kind      string            `json:"kind"`
	Title     string            `json:"title"`
	Revision  int64             `json:"revision"`
	CreatedAt time.Time         `json:"created_at"`
	UpdatedAt time.Time         `json:"updated_at"`
	Content   *WorkspaceContent `json:"content,omitempty"`
	File      *WorkspaceFile    `json:"file,omitempty"`
}

const workspaceColumns = "id,kind,title,revision,created_at,updated_at,file_name,file_mime,file_size"

func workspaceTextOK(text string, limit int) bool {
	return utf8.ValidString(text) && utf8.RuneCountInString(text) <= limit && !strings.ContainsRune(text, 0)
}

func workspaceTitle(title string) (string, error) {
	title = strings.TrimSpace(title)
	if title == "" || !workspaceTextOK(title, workspaceTitleMax) || strings.ContainsFunc(title, unicode.IsControl) {
		return "", ErrValidation
	}
	return title, nil
}

func workspaceContent(in WorkspaceInput, update bool) (WorkspaceInput, error) {
	title, err := workspaceTitle(in.Title)
	if err != nil {
		return WorkspaceInput{}, err
	}
	in.Title = title
	if (update && (in.ExpectedRevision == nil || *in.ExpectedRevision < 1)) ||
		(!update && in.ExpectedRevision != nil) {
		return WorkspaceInput{}, ErrValidation
	}
	switch in.Kind {
	case "note", "document":
		if in.Content.Rows != nil || in.Content.Text == nil || !workspaceTextOK(*in.Content.Text, workspaceTextMax) {
			return WorkspaceInput{}, ErrValidation
		}
	case "table":
		rows := in.Content.Rows
		if in.Content.Text != nil || len(rows) == 0 || len(rows) > workspaceRowsMax ||
			len(rows[0]) == 0 || len(rows[0]) > workspaceColsMax {
			return WorkspaceInput{}, ErrValidation
		}
		for _, row := range rows {
			if len(row) != len(rows[0]) {
				return WorkspaceInput{}, ErrValidation
			}
			for _, cell := range row {
				if !workspaceTextOK(cell, workspaceCellMax) || strings.ContainsAny(cell, "\r\n") {
					return WorkspaceInput{}, ErrValidation
				}
			}
		}
	case "file":
		if !update || in.Content.Text != nil || in.Content.Rows != nil {
			return WorkspaceInput{}, ErrValidation
		}
	default:
		return WorkspaceInput{}, ErrValidation
	}
	return in, nil
}

func workspaceFileInfo(name string, data []byte) (string, string, error) {
	return boundedWorkspaceFileInfo(name, data, WorkspaceFileLimit)
}

func boundedWorkspaceFileInfo(name string, data []byte, limit int) (string, string, error) {
	if len(data) > limit {
		return "", "", ErrWorkspaceFileSize
	}
	name, err := workspaceFileName(name)
	if err != nil {
		return "", "", err
	}
	mime := http.DetectContentType(data)
	ext := strings.ToLower(path.Ext(name))
	switch mime {
	case "application/pdf":
		if ext != ".pdf" || !bytes.HasSuffix(bytes.TrimSpace(data), []byte("%%EOF")) {
			return "", "", ErrWorkspaceFileFormat
		}
	case "image/jpeg", "image/png":
		if (mime == "image/png" && ext != ".png") || (mime == "image/jpeg" && ext != ".jpg" && ext != ".jpeg") {
			return "", "", ErrWorkspaceFileFormat
		}
		config, format, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil || mime != "image/"+format || config.Width < 1 || config.Height < 1 {
			return "", "", ErrWorkspaceFileFormat
		}
	default:
		return "", "", ErrWorkspaceFileFormat
	}
	return name, mime, nil
}

func workspaceFileName(name string) (string, error) {
	name = strings.TrimSpace(path.Base(strings.ReplaceAll(name, "\\", "/")))
	if name == "." || name == ".." || name == "/" || name == "" ||
		!workspaceTextOK(name, 200) || strings.ContainsFunc(name, unicode.IsControl) {
		return "", ErrValidation
	}
	return name, nil
}

func scanWorkspaceItem(row pgx.Row) (*WorkspaceItem, error) {
	item := new(WorkspaceItem)
	var name, mime *string
	var size *int
	var content []byte
	if err := row.Scan(&item.ID, &item.Kind, &item.Title, &item.Revision, &item.CreatedAt, &item.UpdatedAt,
		&name, &mime, &size, &content); err != nil {
		return nil, worksheetError(err)
	}
	if name != nil {
		item.File = &WorkspaceFile{Name: *name, MIME: *mime, Size: *size}
	}
	if content != nil {
		if err := json.Unmarshal(content, &item.Content); err != nil {
			return nil, err
		}
	}
	return item, nil
}

func (db *DB) ListWorkspaceItems(ctx context.Context, teacher, before int64, limit int) ([]WorkspaceItem, error) {
	if before < 0 || limit < 1 || limit > 100 {
		return nil, ErrValidation
	}
	items := make([]WorkspaceItem, 0, limit)
	err := db.learningTx(ctx, teacher, "teacher", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT "+workspaceColumns+`,NULL::jsonb
			FROM teacher_workspace_items WHERE teacher_id=$1 AND ($2::bigint=0 OR id<$2)
			ORDER BY id DESC LIMIT $3`, teacher, before, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			item, err := scanWorkspaceItem(rows)
			if err != nil {
				return err
			}
			items = append(items, *item)
		}
		return rows.Err()
	})
	return items, err
}

func (db *DB) GetWorkspaceItem(ctx context.Context, teacher, id int64) (*WorkspaceItem, error) {
	var item *WorkspaceItem
	err := db.learningTx(ctx, teacher, "teacher", func(tx pgx.Tx) error {
		var err error
		item, err = scanWorkspaceItem(tx.QueryRow(ctx, "SELECT "+workspaceColumns+`,content
			FROM teacher_workspace_items WHERE teacher_id=$1 AND id=$2`, teacher, id))
		return err
	})
	return item, err
}

func (db *DB) CreateWorkspaceItem(ctx context.Context, teacher int64, input WorkspaceInput) (*WorkspaceItem, error) {
	in, err := workspaceContent(input, false)
	if err != nil {
		return nil, err
	}
	var item *WorkspaceItem
	err = db.learningTx(ctx, teacher, "teacher", func(tx pgx.Tx) error {
		item, err = scanWorkspaceItem(tx.QueryRow(ctx, `INSERT INTO teacher_workspace_items (teacher_id,kind,title,content)
			VALUES ($1,$2,$3,$4) RETURNING `+workspaceColumns+",content", teacher, in.Kind, in.Title, in.Content))
		return err
	})
	return item, err
}

func (db *DB) UpdateWorkspaceItem(ctx context.Context, teacher, id int64, input WorkspaceInput) (*WorkspaceItem, error) {
	in, err := workspaceContent(input, true)
	if err != nil {
		return nil, err
	}
	var item *WorkspaceItem
	err = db.learningTx(ctx, teacher, "teacher", func(tx pgx.Tx) error {
		var kind string
		var revision int64
		if err := tx.QueryRow(ctx, `SELECT kind,revision FROM teacher_workspace_items
			WHERE teacher_id=$1 AND id=$2 FOR UPDATE`, teacher, id).Scan(&kind, &revision); err != nil {
			return err
		}
		if revision != *in.ExpectedRevision {
			return ErrRevisionConflict
		}
		if kind != in.Kind {
			return ErrValidation
		}
		item, err = scanWorkspaceItem(tx.QueryRow(ctx, `UPDATE teacher_workspace_items
			SET title=$3,content=CASE WHEN kind='file' THEN NULL ELSE $4::jsonb END,
			    revision=revision+1,updated_at=now()
			WHERE teacher_id=$1 AND id=$2 RETURNING `+workspaceColumns+",content", teacher, id, in.Title, in.Content))
		return err
	})
	return item, err
}

func (db *DB) CreateWorkspaceFile(ctx context.Context, teacher int64, title, filename string, data []byte) (*WorkspaceItem, error) {
	title, err := workspaceTitle(title)
	if err != nil {
		return nil, err
	}
	name, mime, err := workspaceFileInfo(filename, data)
	if err != nil {
		return nil, err
	}
	var item *WorkspaceItem
	err = db.learningTx(ctx, teacher, "teacher", func(tx pgx.Tx) error {
		item, err = scanWorkspaceItem(tx.QueryRow(ctx, `INSERT INTO teacher_workspace_items
			(teacher_id,kind,title,file_name,file_mime,file_data) VALUES ($1,'file',$2,$3,$4,$5)
			RETURNING `+workspaceColumns+",content", teacher, title, name, mime, data))
		return err
	})
	return item, err
}

func (db *DB) ReadWorkspaceFile(ctx context.Context, teacher, id int64) (*WorkspaceFile, []byte, error) {
	file := new(WorkspaceFile)
	var data []byte
	err := db.learningTx(ctx, teacher, "teacher", func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT file_name,file_mime,file_size,file_data FROM teacher_workspace_items
			WHERE teacher_id=$1 AND id=$2 AND kind='file'`, teacher, id).Scan(&file.Name, &file.MIME, &file.Size, &data)
	})
	return file, data, err
}
