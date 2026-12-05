package db

import (
	"context"
	"errors"
	"time"
)

type ImportIssue struct {
	Ref    string `json:"ref"`
	Reason string `json:"reason"`
}

type ImportReport struct {
	Added   int           `json:"added"`
	Updated int           `json:"updated"`
	Errors  int           `json:"errors"`
	Details []ImportIssue `json:"details"`
}

func (report *ImportReport) Saved(result AddTaskResult) {
	if result.WasCreated && result.VersionNum == 1 {
		report.Added++
	} else {
		report.Updated++
	}
}

func (report *ImportReport) Issue(ref, reason string) {
	report.Errors++
	if len(report.Details) < 30 {
		report.Details = append(report.Details, ImportIssue{Ref: ref, Reason: reason})
	}
}

func (db *DB) TrackImport(ctx context.Context, source string, run func(*ImportReport) error) error {
	var id int64
	if err := db.Pool.QueryRow(ctx, "INSERT INTO task_import_runs (source) VALUES ($1) RETURNING id", source).Scan(&id); err != nil {
		return err
	}
	report := ImportReport{Details: []ImportIssue{}}
	runErr := run(&report)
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
	_, err := db.Pool.Exec(finishCtx, `UPDATE task_import_runs SET finished_at=now(), status=$2, added=$3,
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
