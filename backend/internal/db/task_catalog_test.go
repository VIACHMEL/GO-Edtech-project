package db

import (
	"context"
	"fmt"
	"testing"
)

func TestTaskCatalogFiltersBeforePaginationAndFindsExactID(t *testing.T) {
	f := newBlock1Fixture(t)
	var ids []int64
	t.Cleanup(func() {
		if _, err := f.pool.Exec(context.Background(), "DELETE FROM tasks WHERE id=ANY($1::bigint[])", ids); err != nil {
			t.Error(err)
		}
	})
	for i, number := range []int{1, 1, 1, 2} {
		task, err := f.db.AddTask(f.ctx, &Task{
			SourceURL:  fmt.Sprintf("https://example.test/catalog/%d/%d", f.stamp, i),
			SourceSite: "test", Subject: "math", Year: 2969, ExamType: "ege",
			TaskNumber: number, TaskType: "short_answer", ContentText: fmt.Sprintf("Catalog task %d for reader", i), Answer: "42",
		})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, task.TaskID)
	}

	filter := TaskFilter{Subject: "math", Year: 2969, TaskNumber: 1, TaskType: "short_answer", Limit: 2}
	first, err := f.db.ListTaskCatalog(f.ctx, filter, 0, 0)
	if err != nil || len(first.Tasks) != 2 || first.Tasks[0].ID != ids[2] || first.Tasks[1].ID != ids[1] ||
		first.NextBeforeID == nil || *first.NextBeforeID != ids[1] {
		t.Fatalf("first page = %+v, err = %v", first, err)
	}
	next, err := f.db.ListTaskCatalog(f.ctx, filter, 0, *first.NextBeforeID)
	if err != nil || len(next.Tasks) != 1 || next.Tasks[0].ID != ids[0] || next.NextBeforeID != nil {
		t.Fatalf("next page = %+v, err = %v", next, err)
	}
	exact, err := f.db.ListTaskCatalog(f.ctx, filter, ids[0], 0)
	if err != nil || len(exact.Tasks) != 1 || exact.Tasks[0].ID != ids[0] || exact.NextBeforeID != nil {
		t.Fatalf("exact = %+v, err = %v", exact, err)
	}
	excluded, err := f.db.ListTaskCatalog(f.ctx, filter, ids[3], 0)
	if err != nil || len(excluded.Tasks) != 0 || excluded.NextBeforeID != nil {
		t.Fatalf("excluded = %+v, err = %v", excluded, err)
	}
	filter.Search = "0 for READER"
	found, err := f.db.ListTaskCatalog(f.ctx, filter, 0, 0)
	if err != nil || found.Total != 1 || len(found.Tasks) != 1 || found.Tasks[0].ID != ids[0] {
		t.Fatalf("whole catalog search: %+v %v", found, err)
	}
	filter.Search = "1"
	byNumber, err := f.db.ListTaskCatalog(f.ctx, filter, 0, 0)
	if err != nil || byNumber.Total != 3 || len(byNumber.Tasks) != 2 || byNumber.NextBeforeID == nil {
		t.Fatalf("number search: %+v %v", byNumber, err)
	}
	rows, err := f.db.CatalogAvailability(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, r := range rows {
		if r.Subject == "math" && r.Exam == "ege" && r.Number == 1 {
			count += r.Count
		}
	}
	if count < 3 {
		t.Fatalf("real catalog count %d", count)
	}
	filter.Search = "Localized topic"
	filter.TopicKeys = []string{"math:ege:1"}
	themed, err := f.db.ListTaskCatalog(f.ctx, filter, 0, 0)
	if err != nil || themed.Total != 3 {
		t.Fatalf("topic matches: %+v %v", themed, err)
	}
	filter.Search = ""
	legacy, err := f.db.ListTasks(f.ctx, filter)
	if err != nil || len(legacy) != 2 {
		t.Fatalf("legacy selection has %d tasks, err = %v", len(legacy), err)
	}
}

func TestOGEMathCatalogSubtypes(t *testing.T) {
	f := newBlock1Fixture(t)
	var ids []int64
	t.Cleanup(func() {
		if _, err := f.pool.Exec(context.Background(), "DELETE FROM tasks WHERE id=ANY($1::bigint[])", ids); err != nil {
			t.Error(err)
		}
	})
	for i, metadata := range []map[string]any{
		{"subtype": "Tariffs", "section_title": "Source section"},
		{"section_title": "Plans"},
		{},
	} {
		added, err := f.db.AddTask(f.ctx, &Task{
			SourceURL:  fmt.Sprintf("https://example.test/oge-subtypes/%d/%d", f.stamp, i),
			SourceSite: "test", Subject: "math", ExamType: "oge", Year: 2969,
			TaskNumber: 913, TaskType: "short_answer", Metadata: metadata,
			ContentText: fmt.Sprintf("Catalog task %d", i), Answer: "1",
		})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, added.TaskID)
	}
	filter := TaskFilter{Subject: "math", ExamType: "oge", Year: 2969, TaskNumber: 913, Sort: "subtype", Limit: 1}
	first, err := f.db.ListTaskCatalog(f.ctx, filter, 0, 0)
	if err != nil || len(first.Tasks) != 1 || first.Tasks[0].ID != ids[1] || first.NextBeforeID == nil {
		t.Fatalf("first: %+v %v", first, err)
	}
	second, err := f.db.ListTaskCatalog(f.ctx, filter, 0, *first.NextBeforeID)
	if err != nil || len(second.Tasks) != 1 || second.Tasks[0].ID != ids[0] || second.NextBeforeID == nil {
		t.Fatalf("second: %+v %v", second, err)
	}
	last, err := f.db.ListTaskCatalog(f.ctx, filter, 0, *second.NextBeforeID)
	if err != nil || len(last.Tasks) != 1 || last.Tasks[0].ID != ids[2] || last.NextBeforeID != nil {
		t.Fatalf("uncategorized: %+v %v", last, err)
	}
	filter.Subtype = "Tariffs"
	matching, err := f.db.ListTaskCatalog(f.ctx, filter, 0, 0)
	if err != nil || len(matching.Tasks) != 1 || OGEMathSubtype(matching.Tasks[0]) != "Tariffs" {
		t.Fatalf("filter: %+v %v", matching, err)
	}
	options, err := f.db.ListOGEMathSubtypes(f.ctx, 913)
	if err != nil || len(options) != 2 || options[0] != "Plans" || options[1] != "Tariffs" {
		t.Fatalf("options: %+v %v", options, err)
	}
}

func TestPickTaskGroupsSeparatesLevelsAndReportsShortage(t *testing.T) {
	f := newBlock1Fixture(t)
	ids := make([]int64, 0, 3)
	t.Cleanup(func() {
		if _, err := f.pool.Exec(context.Background(), "DELETE FROM tasks WHERE id=ANY($1::bigint[])", ids); err != nil {
			t.Error(err)
		}
	})
	for i, level := range []string{"base", "base", "advanced"} {
		task, err := f.db.AddTask(f.ctx, &Task{
			SourceURL:  fmt.Sprintf("https://example.test/pick/%d/%d", f.stamp, i),
			SourceSite: "test", Subject: "math", Year: 2026, ExamType: "ege",
			TaskNumber: 901, TaskType: "short_answer", ContentText: "Pick task", Answer: "42",
			Metadata: map[string]any{"difficulty": level},
		})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, task.TaskID)
	}
	groups, err := f.db.PickTaskGroups(f.ctx, TaskPickRequest{
		Subject: "math", ExamType: "ege", ExcludeTaskIDs: []int64{ids[0]},
		Requirements: []TaskRequirement{
			{TaskNumber: 901, Count: 2},
			{TaskNumber: 901, Difficulty: "advanced", Count: 1},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 2 || len(groups[0].Tasks) != 1 || groups[0].Tasks[0].ID != ids[1] ||
		groups[0].Missing != 1 || len(groups[1].Tasks) != 1 || groups[1].Tasks[0].ID != ids[2] || groups[1].Missing != 0 {
		t.Fatalf("unexpected selection: %+v", groups)
	}
}
