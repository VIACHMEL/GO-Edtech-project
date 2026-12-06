package db

import (
	"context"

	"github.com/jackc/pgx/v5"
)

const JournalCoverLimit = 5 * 1024 * 1024

func (db *DB) SetJournalCover(ctx context.Context, teacher, student int64, name string, data []byte) error {
	_, mediaType, err := boundedWorkspaceFileInfo(name, data, JournalCoverLimit)
	if err != nil {
		return err
	}
	if mediaType != "image/jpeg" && mediaType != "image/png" {
		return ErrWorkspaceFileFormat
	}
	return db.learningTx(ctx, teacher, "teacher", func(tx pgx.Tx) error {
		var id int64
		if err := tx.QueryRow(ctx, `SELECT ts.student_id FROM teacher_students ts
 JOIN users s ON s.id=ts.student_id AND s.role='student' AND s.status='active'
 WHERE ts.teacher_id=$1 AND ts.student_id=$2 AND ts.status='active' FOR SHARE OF ts`, teacher, student).Scan(&id); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO journal_covers(teacher_id,student_id,mime,data) VALUES($1,$2,$3,$4)
 ON CONFLICT(teacher_id,student_id) DO UPDATE SET mime=excluded.mime,data=excluded.data`, teacher, student, mediaType, data)
		return err
	})
}

func (db *DB) ReadJournalCover(ctx context.Context, teacher, student int64) (string, []byte, error) {
	var mediaType string
	var data []byte
	err := db.learningTx(ctx, teacher, "teacher", func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT c.mime,c.data FROM journal_covers c
 JOIN teacher_students ts ON ts.teacher_id=c.teacher_id AND ts.student_id=c.student_id AND ts.status='active'
 JOIN users s ON s.id=ts.student_id AND s.role='student' AND s.status='active'
 WHERE c.teacher_id=$1 AND c.student_id=$2`, teacher, student).Scan(&mediaType, &data)
	})
	return mediaType, data, err
}

func (db *DB) ResetJournalCover(ctx context.Context, teacher, student int64) error {
	return db.learningTx(ctx, teacher, "teacher", func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `DELETE FROM journal_covers c USING teacher_students ts
 WHERE c.teacher_id=$1 AND c.student_id=$2 AND ts.teacher_id=c.teacher_id AND ts.student_id=c.student_id AND ts.status='active'`, teacher, student)
		return err
	})
}
