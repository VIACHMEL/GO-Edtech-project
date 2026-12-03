package db

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

func (db *DB) ReserveReminder(ctx context.Context, teacher, assignmentID int64, operationID string) (string, string, error) {
	var id, status string
	err := db.learningTx(ctx, teacher, "teacher", func(tx pgx.Tx) error {
		// Serialize both operation replay and the assignment-wide cooldown.
		var assignment int64
		err := tx.QueryRow(ctx, `SELECT id FROM assignments WHERE id=$1 AND assigned_by=$2 FOR UPDATE`, assignmentID, teacher).Scan(&assignment)
		if err != nil {
			return err
		}
		if operationID != "" {
			err = tx.QueryRow(ctx, `SELECT status FROM reminder_operations WHERE assignment_id=$1 AND operation_id=$2::text::uuid`, assignmentID, operationID).Scan(&status)
			if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
		var coolingDown bool
		err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM reminder_operations
			WHERE assignment_id=$1 AND status IN ('pending','sent') AND created_at > now()-interval '1 minute')`, assignmentID).Scan(&coolingDown)
		if err != nil {
			return err
		}
		if coolingDown {
			status = "cooldown"
			return nil
		}
		return tx.QueryRow(ctx, `INSERT INTO reminder_operations (assignment_id, operation_id)
			VALUES ($1, COALESCE(NULLIF($2,'')::uuid, gen_random_uuid())) RETURNING operation_id::text`, assignmentID, operationID).Scan(&id)
	})
	return id, status, err
}

func (db *DB) FinishReminder(ctx context.Context, assignmentID int64, operationID, status string) error {
	_, err := db.Pool.Exec(ctx, `UPDATE reminder_operations SET status=$3
		WHERE assignment_id=$1 AND operation_id=$2::text::uuid AND status='pending'`, assignmentID, operationID, status)
	return err
}
