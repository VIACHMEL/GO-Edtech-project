package db

import (
	"os"
	"testing"
)

func TestDeadlineMigrationDoesNotGuessOldOnTimeSubmissions(t *testing.T) {
	f := newBlock1Fixture(t)
	tx, err := f.pool.Begin(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(f.ctx)
	// A transaction-local legacy table shadows the real one; no existing rows change.
	_, err = tx.Exec(f.ctx, `CREATE TEMP TABLE attempts(submitted_at timestamptz,is_late boolean) ON COMMIT DROP;
 INSERT INTO attempts VALUES (now(),true),(now(),false),(NULL,false)`)
	if err != nil {
		t.Fatal(err)
	}
	migration, err := os.ReadFile("migrations/000019_submission_deadline.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(f.ctx, string(migration)); err != nil {
		t.Fatal(err)
	}
	var known, unknown int
	if err := tx.QueryRow(f.ctx, "SELECT count(*) FILTER(WHERE had_deadline IS TRUE),count(*) FILTER(WHERE had_deadline IS NULL) FROM attempts").Scan(&known, &unknown); err != nil {
		t.Fatal(err)
	}
	if known != 1 || unknown != 2 {
		t.Fatal("migration guessed historical deadlines", known, unknown)
	}
}
