package db

import (
	"context"
	"fmt"
	"testing"
)

func TestImportIsAtomicAndVersionsAllPublishedFields(t *testing.T) {
	f := newBlock1Fixture(t)
	url := fmt.Sprintf("https://example.test/import/%d", f.stamp)
	t.Cleanup(func() {
		_, err := f.pool.Exec(context.Background(), "DELETE FROM tasks WHERE source_url=$1", url)
		if err != nil {
			t.Error(err)
		}
	})
	task := &Task{SourceURL: url, SourceSite: "kompege.ru", Subject: "informatics", ExamType: "ege", TaskNumber: 9, ContentText: "Test", Answer: "A", Metadata: map[string]any{"content_html": "<p>Test</p>"}}
	asset := TaskArtifact{ArtifactKey: "file_1", Type: ArtifactTypeAttachment, Checksum: "first", FileSize: 5, FilePath: "first.txt"}
	save := func(want int) int64 {
		t.Helper()
		rows, err := f.db.ImportTasks(f.ctx, []TaskImport{{Task: task, Artifacts: []TaskArtifact{asset}}})
		if err != nil || len(rows) != 1 || rows[0].VersionNum != want {
			t.Fatalf("want version %d: %+v %v", want, rows, err)
		}
		return rows[0].VersionID
	}
	first := save(1)
	if save(1) != first {
		t.Fatal("duplicate")
	}
	task.Answer = "B"
	save(2)
	task.Metadata["content_html"] = "<b>Test</b>"
	save(3)
	task.Solution = "updated"
	save(4)
	asset.Checksum = "second"
	asset.FilePath = "second.txt"
	last := save(5)
	task.Answer = "C"
	_, err := f.db.ImportTasks(f.ctx, []TaskImport{{Task: task, Artifacts: []TaskArtifact{asset, asset}}})
	if err == nil {
		t.Fatal("duplicate artifact key must roll back")
	}
	var current int64
	var answer, checksum string
	var count int
	err = f.pool.QueryRow(f.ctx, `SELECT t.current_version_id,v.answer,a.checksum,(SELECT count(*) FROM task_versions WHERE task_id=t.id)
 FROM tasks t JOIN task_versions v ON v.task_id=t.id JOIN task_artifacts a ON a.task_version_id=v.id WHERE v.id=$1`, first).Scan(&current, &answer, &checksum, &count)
	if err != nil || answer != "A" || checksum != "first" || current != last || count != 5 {
		t.Fatalf("inconsistent versions %v %d %d %s %s", err, current, count, answer, checksum)
	}
}

func TestImportReportKeepsAllReferences(t *testing.T) {
	r := new(ImportReport)
	for i := range 60 {
		r.Issue(fmt.Sprintf("%d:21", i), "test")
	}
	if len(r.Details) != 60 || r.Details[59].Ref != "59:21" {
		t.Fatal("lost partial references")
	}
}

func TestImportRunKeepsPartialFailures(t *testing.T) {
	f := newBlock1Fixture(t)
	const site = "kompege.ru"
	var lastID int64
	if err := f.pool.QueryRow(f.ctx, "SELECT coalesce(max(id),0) FROM task_import_runs").Scan(&lastID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := f.pool.Exec(context.Background(), "DELETE FROM task_import_runs WHERE id>$1 AND source=$2", lastID, site); err != nil {
			t.Error(err)
		}
	})
	err := f.db.TrackImport(f.ctx, site, func(report *ImportReport) error {
		for i := range 32 {
			report.Issue(fmt.Sprintf("%d:20", i), "test")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	runs, err := f.db.AdminImportRuns(f.ctx, site, true, 1)
	if err != nil || len(runs) != 1 || runs[0].Status != "completed_with_errors" || len(runs[0].Details) != 32 {
		t.Fatalf("incomplete audit log: %v %v", runs, err)
	}
}
