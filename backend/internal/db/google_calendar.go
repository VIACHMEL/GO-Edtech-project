package db

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

type CalendarInterval struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

type GoogleCalendarConnection struct {
	ID         string
	Credential []byte
}

func (db *DB) GoogleCalendarConnection(ctx context.Context, teacher int64) (GoogleCalendarConnection, error) {
	var result GoogleCalendarConnection
	err := db.learningTx(ctx, teacher, "teacher", func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT id::text, credential FROM google_calendar_connections WHERE teacher_id=$1`, teacher).
			Scan(&result.ID, &result.Credential)
	})
	return result, err
}

func (db *DB) BeginGoogleCalendarOAuth(ctx context.Context, teacher int64, state, verifier []byte) error {
	return db.learningTx(ctx, teacher, "teacher", func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO google_calendar_oauth(teacher_id,state_hash,verifier) VALUES($1,$2,$3)
			ON CONFLICT (teacher_id) DO UPDATE SET state_hash=excluded.state_hash, verifier=excluded.verifier,
			expires_at=excluded.expires_at, claimed=false`, teacher, state, verifier)
		return err
	})
}

func (db *DB) ClaimGoogleCalendarOAuth(ctx context.Context, teacher int64, state []byte) ([]byte, error) {
	var verifier []byte
	err := db.learningTx(ctx, teacher, "teacher", func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `UPDATE google_calendar_oauth SET claimed=true WHERE teacher_id=$1 AND state_hash=$2
			AND expires_at>now() AND NOT claimed RETURNING verifier`, teacher, state).Scan(&verifier)
	})
	return verifier, err
}

func (db *DB) FinishGoogleCalendarOAuth(ctx context.Context, teacher int64, state, encrypted []byte) error {
	return db.learningTx(ctx, teacher, "teacher", func(tx pgx.Tx) error {
		result, err := tx.Exec(ctx, `DELETE FROM google_calendar_oauth WHERE teacher_id=$1 AND state_hash=$2
			AND claimed AND expires_at>now()`, teacher, state)
		if err != nil {
			return err
		}
		if result.RowsAffected() == 0 {
			return ErrConflict
		}
		if len(encrypted) == 0 {
			return nil
		}
		result, err = tx.Exec(ctx, `INSERT INTO google_calendar_connections(teacher_id,credential) VALUES($1,$2)
			ON CONFLICT (teacher_id) DO NOTHING`, teacher, encrypted)
		if err == nil && result.RowsAffected() == 0 {
			return ErrConflict
		}
		return err
	})
}

func (db *DB) DisconnectGoogleCalendar(ctx context.Context, teacher int64) error {
	return db.learningTx(ctx, teacher, "teacher", func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM google_calendar_oauth WHERE teacher_id=$1`, teacher); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM google_calendar_connections WHERE teacher_id=$1`, teacher)
		return err
	})
}

func (db *DB) GoogleCalendarLocalBusy(ctx context.Context, teacher int64, from, to time.Time) ([]CalendarInterval, error) {
	var result []CalendarInterval
	err := db.learningTx(ctx, teacher, "teacher", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT start_at,end_at FROM lessons WHERE teacher_id=$1 AND start_at<$3 AND end_at>$2`, teacher, from, to)
		if err != nil {
			return err
		}
		result, err = pgx.CollectRows(rows, pgx.RowToStructByPos[CalendarInterval])
		return err
	})
	return result, err
}

func (db *DB) GoogleCalendarExportRevision(ctx context.Context, teacher, lesson int64) (*int64, error) {
	var revision *int64
	err := db.learningTx(ctx, teacher, "teacher", func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT synced_revision FROM google_calendar_exports WHERE teacher_id=$1 AND lesson_id=$2`, teacher, lesson).Scan(&revision)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	})
	return revision, err
}

// RequestGoogleCalendarExport persists intent before contacting Google. Existing intent is safe to retry.
func (db *DB) RequestGoogleCalendarExport(ctx context.Context, teacher, lesson int64, connection string) error {
	return db.learningTx(ctx, teacher, "teacher", func(tx pgx.Tx) error {
		var allowed int64
		err := tx.QueryRow(ctx, `SELECT l.id FROM lessons l JOIN google_calendar_connections c ON c.teacher_id=l.teacher_id
			WHERE l.teacher_id=$1 AND l.id=$2 AND c.id=$3::text::uuid FOR SHARE OF c,l`, teacher, lesson, connection).Scan(&allowed)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO google_calendar_exports(teacher_id,lesson_id) VALUES($1,$2)
			ON CONFLICT (teacher_id,lesson_id) DO NOTHING`, teacher, lesson)
		return err
	})
}

// SyncGoogleCalendarExport serializes writes for the same lesson and loads its latest committed revision.
func (db *DB) SyncGoogleCalendarExport(ctx context.Context, teacher, lesson int64, connection string, export func(Lesson) error) error {
	return db.learningTx(ctx, teacher, "teacher", func(tx pgx.Tx) error {
		var linkedID string
		if err := tx.QueryRow(ctx, `SELECT id::text FROM google_calendar_connections WHERE teacher_id=$1 FOR SHARE`, teacher).Scan(&linkedID); err != nil {
			return err
		}
		if linkedID != connection {
			return ErrConflict
		}
		var revision int64
		if err := tx.QueryRow(ctx, `SELECT synced_revision FROM google_calendar_exports WHERE teacher_id=$1 AND lesson_id=$2 FOR UPDATE`, teacher, lesson).Scan(&revision); err != nil {
			return err
		}
		current, err := getTeacherLesson(ctx, tx, teacher, lesson)
		if err != nil {
			return err
		}
		if err := export(current); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE google_calendar_exports SET synced_revision=$3 WHERE teacher_id=$1 AND lesson_id=$2`, teacher, lesson, current.Revision)
		return err
	})
}
