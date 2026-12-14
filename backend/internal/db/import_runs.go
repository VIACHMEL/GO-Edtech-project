package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

type ImportIssue struct {
	Ref    string `json:"ref"`
	Reason string `json:"reason"`
}

type ImportReport struct {
	Added      int           `json:"added"`
	Updated    int           `json:"updated"`
	Errors     int           `json:"errors"`
	Details    []ImportIssue `json:"details"`
	checkpoint func()
}

func (report *ImportReport) Saved(result AddTaskResult) {
	if result.WasCreated && result.VersionNum == 1 {
		report.Added++
	} else {
		report.Updated++
	}
	if report.checkpoint != nil && (report.Added+report.Updated)%25 == 0 {
		report.checkpoint()
	}
}

func (report *ImportReport) Issue(ref, reason string) {
	report.Errors++
	report.Details = append(report.Details, ImportIssue{Ref: ref, Reason: reason})
	if report.checkpoint != nil {
		report.checkpoint()
	}
}

func (db *DB) TrackImport(ctx context.Context, source string, run func(*ImportReport) error) error {
	// A dedicated connection releases its session lock even after process termination.
	lock, err := pgx.ConnectConfig(ctx, db.Pool.Config().ConnConfig.Copy())
	if err != nil {
		return err
	}
	defer lock.Close(context.Background())
	var acquired bool
	if err := lock.QueryRow(ctx, "SELECT pg_try_advisory_lock(72141,hashtext($1))", source).Scan(&acquired); err != nil {
		return err
	}
	if !acquired {
		return fmt.Errorf("уже идёт импорт %s", source)
	}
	_, err = lock.Exec(ctx, `UPDATE task_import_runs SET status='failed',finished_at=now(),errors=errors+1,
 details=details||'[{"ref":"","reason":"Импорт прерван. Счётчики на момент последней записи."}]'::jsonb
 WHERE source=$1 AND status='running'`, source)
	if err != nil {
		return err
	}
	var id int64
	if err := lock.QueryRow(ctx, "INSERT INTO task_import_runs (source) VALUES ($1) RETURNING id", source).Scan(&id); err != nil {
		return err
	}
	report := ImportReport{Details: []ImportIssue{}}
	var checkpointErr error
	report.checkpoint = func() {
		if checkpointErr != nil {
			return
		}
		_, checkpointErr = lock.Exec(ctx, `UPDATE task_import_runs SET added=$2,updated=$3,errors=$4,details=$5 WHERE id=$1`, id, report.Added, report.Updated, report.Errors, report.Details)
	}
	runErr := run(&report)
	runErr = errors.Join(runErr, checkpointErr)
	status := "completed"
	if report.Errors > 0 {
		status = "completed_with_errors"
	}
	if runErr != nil {
		status = "failed"
		if report.Errors == 0 {
			report.Issue("", "Импорт завершился ошибкой. Подробности в выводе команды.")
		}
	}
	finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	_, err = lock.Exec(finishCtx, `UPDATE task_import_runs SET finished_at=now(), status=$2, added=$3,
		updated=$4, errors=$5, details=$6 WHERE id=$1`, id, status, report.Added, report.Updated, report.Errors, report.Details)
	return errors.Join(runErr, err)
}

type AdminImportRun struct {
	ID         int64      `json:"id"`
	Source     string     `json:"source"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
	Status     string     `json:"status"`
	ImportReport
}

type AdminBankCounts struct {
	Total    int64            `json:"total"`
	BySource map[string]int64 `json:"by_source"`
}

func (db *DB) AdminBankCounts(ctx context.Context) (AdminBankCounts, error) {
	counts := AdminBankCounts{BySource: make(map[string]int64)}
	rows, err := db.Pool.Query(ctx, `SELECT t.source_site, count(*)
		FROM tasks t JOIN task_versions v ON v.id = t.current_version_id AND v.task_id = t.id
		GROUP BY t.source_site`)
	if err != nil {
		return counts, err
	}
	defer rows.Close()
	for rows.Next() {
		var source string
		var count int64
		if err := rows.Scan(&source, &count); err != nil {
			return counts, err
		}
		counts.BySource[source] = count
		counts.Total += count
	}
	return counts, rows.Err()
}

func (db *DB) AdminImportRuns(ctx context.Context, source string, onlyErrors bool, limit int) ([]AdminImportRun, error) {
	rows, err := db.Pool.Query(ctx, `SELECT id, source, started_at, finished_at, status, added, updated, errors, details
		FROM task_import_runs WHERE ($1 = '' OR source = $1) AND (NOT $2 OR errors > 0)
		ORDER BY id DESC LIMIT $3`, source, onlyErrors, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	runs := make([]AdminImportRun, 0)
	for rows.Next() {
		var run AdminImportRun
		if err := rows.Scan(&run.ID, &run.Source, &run.StartedAt, &run.FinishedAt, &run.Status,
			&run.Added, &run.Updated, &run.Errors, &run.Details); err != nil {
			return nil, err
		}
		runs = append(runs, run)
	}
	return runs, rows.Err()
}
