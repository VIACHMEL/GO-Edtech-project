package db

import (
	"context"
	"fmt"
	"testing"
)

func TestOGEMathRepeatImportPreservesVerifiedBlockForSameVersion(t *testing.T) {
	f := newBlock1Fixture(t)
	baseURL := fmt.Sprintf("https://example.test/oge-block/%d/", f.stamp)
	t.Cleanup(func() {
		if _, err := f.pool.Exec(context.Background(), "DELETE FROM tasks WHERE source_url IN ($1, $2)", baseURL+"1", baseURL+"2"); err != nil {
			t.Error(err)
		}
	})

	tasks := []*Task{
		{SourceURL: baseURL + "1", SourceSite: "test", Subject: "math", ExamType: "oge", TaskNumber: 1, ContentText: "First question"},
		{SourceURL: baseURL + "2", SourceSite: "test", Subject: "math", ExamType: "oge", TaskNumber: 2, ContentText: "Second question"},
	}
	ids := make([]int64, len(tasks))
	versions := make([]int64, len(tasks))
	for i, task := range tasks {
		task.Metadata = map[string]any{"related_block_id": baseURL, "related_block_common_text": "Examine the same map."}
		added, err := f.db.AddTask(f.ctx, task)
		if err != nil {
			t.Fatal(err)
		}
		ids[i], versions[i] = added.TaskID, added.VersionID
		task.Metadata = map[string]any{"section_url": baseURL}
	}

	if err := f.db.AddTasks(f.ctx, tasks); err != nil {
		t.Fatal(err)
	}
	for i, id := range ids {
		saved, err := f.db.GetTask(f.ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if saved.CurrentVersionID != versions[i] || saved.SourceURL != tasks[i].SourceURL || saved.Metadata["section_url"] != baseURL {
			t.Fatalf("repeat import changed the version or lost source data: %+v", saved)
		}
		blocks, err := f.db.TaskRelatedBlocks(f.ctx, []*Task{saved})
		if err != nil {
			t.Fatal(err)
		}
		block := blocks[id]
		if block.CommonText != "Examine the same map." || len(block.Tasks) != 2 || block.Tasks[0].ID != ids[0] || block.Tasks[1].ID != ids[1] {
			t.Fatalf("repeat import lost the verified block: %+v", block)
		}
	}

	tasks[0].ContentText = "Question with a changed condition"
	if err := f.db.AddTasks(f.ctx, tasks[:1]); err != nil {
		t.Fatal(err)
	}
	saved, err := f.db.GetTask(f.ctx, ids[0])
	if err != nil {
		t.Fatal(err)
	}
	if saved.CurrentVersionID == versions[0] || saved.Metadata["related_block_id"] != nil || saved.Metadata["related_block_common_text"] != nil {
		t.Fatalf("unverified condition inherited the previous block: %+v", saved)
	}
}
