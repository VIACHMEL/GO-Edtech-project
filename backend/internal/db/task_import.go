package db

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"sort"

	"github.com/jackc/pgx/v5"
)

type TaskImport struct {
	Task      *Task
	Artifacts []TaskArtifact
}

// Each entry points at files already verified and stored by their digest.
// A block, including its current version pointers, becomes visible at commit.
func (db *DB) ImportTasks(ctx context.Context, batch []TaskImport) ([]AddTaskResult, error) {
	tx, err := db.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(context.Background())
	results := make([]AddTaskResult, 0, len(batch))
	for _, entry := range batch {
		res, err := entry.insert(ctx, tx)
		if err != nil {
			return nil, err
		}
		results = append(results, res)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return results, nil
}

func (entry TaskImport) insert(ctx context.Context, tx pgx.Tx) (res AddTaskResult, err error) {
	t := entry.Task
	if t == nil {
		return res, ErrValidation
	}
	prepareTask(t)
	if err = validateTask(t); err != nil {
		return
	}
	keys := make([]string, 0, len(entry.Artifacts))
	for _, a := range entry.Artifacts {
		if err = validateArtifactType(a.Type); err != nil {
			return
		}
		if _, err = validateArtifactKey(a.ArtifactKey); err != nil {
			return
		}
		if a.ArtifactKey == "" || a.FilePath == "" || a.Checksum == "" || a.FileSize <= 0 {
			return res, fmt.Errorf("%w: incomplete artifact", ErrValidation)
		}
		data, _ := json.Marshal([]string{a.Type, a.ArtifactKey, a.OriginalFilename, a.Checksum})
		keys = append(keys, string(data))
	}
	if len(keys) > 0 {
		sort.Strings(keys)
		data, _ := json.Marshal(keys)
		t.ContentHash = fmt.Sprintf("%x", sha256.Sum256(append([]byte(t.ContentHash), data...)))
	}
	// Reuse pre-upgrade versions only after comparing their entire published payload.
	legacy := fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%s:%d:%s", t.Subject, t.TaskNumber, t.ContentText))))
	html, _ := t.Metadata["content_html"].(string)
	solutionHTML, _ := t.Metadata["solution_html"].(string)
	var legacyID int64
	err = tx.QueryRow(ctx, `SELECT v.id FROM tasks t JOIN task_versions v ON v.id=t.current_version_id
 WHERE t.source_url=$1 AND v.content_hash=$2 AND v.content_text=$3 AND v.condition_html=$4
 AND coalesce(v.answer,'')=$5 AND coalesce(v.solution,'')=$6 AND coalesce(t.metadata->>'solution_html','')=$7`,
		t.SourceURL, legacy, t.ContentText, html, t.Answer, t.Solution, solutionHTML).Scan(&legacyID)
	if err != nil && err != pgx.ErrNoRows {
		return
	}
	if legacyID != 0 {
		rows, e := tx.Query(ctx, `SELECT type,artifact_key,coalesce(original_filename,''),coalesce(checksum,''),status FROM task_artifacts WHERE task_version_id=$1`, legacyID)
		if e != nil {
			return res, e
		}
		old := []string{}
		for rows.Next() {
			var kind, key, name, checksum, status string
			if e = rows.Scan(&kind, &key, &name, &checksum, &status); e != nil {
				rows.Close()
				return res, e
			}
			if status != "done" {
				checksum = ""
			}
			data, _ := json.Marshal([]string{kind, key, name, checksum})
			old = append(old, string(data))
		}
		if rows.Err() != nil {
			return res, rows.Err()
		}
		sort.Strings(old)
		if slices.Equal(old, keys) {
			t.ContentHash = legacy
		}
	}
	err = tx.QueryRow(ctx, upsertTaskQuery, buildTaskArgs(t)...).Scan(&res.TaskID, &res.VersionID, &res.VersionNum, &res.WasCreated)
	if err != nil {
		return
	}
	if !res.WasCreated {
		return res, nil
	}
	for _, a := range entry.Artifacts {
		_, err = tx.Exec(ctx, `INSERT INTO task_artifacts(task_version_id,type,artifact_key,external_url,original_filename,status,storage_type,file_path,mime_type,file_size,checksum,error_message)
   VALUES($1,$2,$3,nullif($4,''),nullif($5,''),'done','local',$6,$7,$8,$9,'')`, res.VersionID, a.Type, a.ArtifactKey, a.ExternalURL, a.OriginalFilename, a.FilePath, a.MimeType, a.FileSize, a.Checksum)
		if err != nil {
			return
		}
	}
	return res, nil
}
