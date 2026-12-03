package db

import (
	"archive/zip"
	"bytes"
	"context"
	"path"
	"strings"

	"github.com/jackc/pgx/v5"
)

const JournalFileLimit = 10 * 1024 * 1024
const journalPPTXMIME = "application/vnd.openxmlformats-officedocument.presentationml.presentation"

func journalFileInfo(name string, data []byte) (string, string, error) {
	if len(data) > JournalFileLimit {
		return "", "", ErrWorkspaceFileSize
	}
	name, err := workspaceFileName(name)
	if err != nil {
		return "", "", err
	}
	if !strings.EqualFold(path.Ext(name), ".pptx") {
		return boundedWorkspaceFileInfo(name, data, JournalFileLimit)
	}
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(archive.File) > 4000 {
		return "", "", ErrWorkspaceFileFormat
	}
	needed := map[string]bool{"[Content_Types].xml": false, "_rels/.rels": false, "ppt/presentation.xml": false}
	for _, entry := range archive.File {
		if seen, found := needed[entry.Name]; found {
			if seen || entry.FileInfo().IsDir() || entry.UncompressedSize64 == 0 {
				return "", "", ErrWorkspaceFileFormat
			}
			needed[entry.Name] = true
		}
	}
	for _, found := range needed {
		if !found {
			return "", "", ErrWorkspaceFileFormat
		}
	}
	return name, journalPPTXMIME, nil
}

func (db *DB) AddJournalMaterial(ctx context.Context, teacher, student, lesson int64, name string, data []byte, shared bool) (JournalMaterial, error) {
	var material JournalMaterial
	name, mime, err := journalFileInfo(name, data)
	if err != nil {
		return material, err
	}
	err = db.learningTx(ctx, teacher, "teacher", func(tx pgx.Tx) error {
		if err := journalLockLesson(ctx, tx, teacher, student, lesson); err != nil {
			return err
		}
		var count int64
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM journal_materials WHERE lesson_id=$1 AND student_id=$2`, lesson, student).Scan(&count); err != nil {
			return err
		}
		if count >= 30 {
			return ErrConflict
		}
		if err := ensureJournalEntry(ctx, tx, lesson, student); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `INSERT INTO journal_materials(lesson_id,student_id,name,mime,data,shared)
 VALUES($1,$2,$3,$4,$5,$6) RETURNING id,name,shared`, lesson, student, name, mime, data, shared).Scan(&material.ID, &material.Name, &material.Shared)
	})
	return material, err
}

func (db *DB) ShareJournalMaterial(ctx context.Context, teacher, student, lesson, material int64, shared bool) error {
	return db.learningTx(ctx, teacher, "teacher", func(tx pgx.Tx) error {
		if err := journalLockLesson(ctx, tx, teacher, student, lesson); err != nil {
			return err
		}
		result, err := tx.Exec(ctx, `UPDATE journal_materials SET shared=$4 WHERE id=$1 AND lesson_id=$2 AND student_id=$3`, material, lesson, student, shared)
		if err == nil && result.RowsAffected() == 0 {
			return ErrNotFound
		}
		return err
	})
}

func (db *DB) ReadJournalMaterial(ctx context.Context, actor, material int64) (WorkspaceFile, []byte, error) {
	var file WorkspaceFile
	var data []byte
	err := db.learningTx(ctx, actor, "", func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT m.name,m.mime,octet_length(m.data),m.data`+journalLessonScope+`
 JOIN journal_materials m ON m.lesson_id=l.id AND m.student_id=s.id
 WHERE m.id=$1 AND (t.id=$2 OR (s.id=$2 AND m.shared))`, material, actor).Scan(&file.Name, &file.MIME, &file.Size, &data)
	})
	return file, data, err
}
