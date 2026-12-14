package main

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
)

// Exercise the end-to-end catalog contract rather than a hard-coded list of topics.
func TestOGEMathAllNumbersBankAndDraftHTTP(t *testing.T) {
	f := connectedFixture(t)
	token := f.tokens[f.teacher.ID]
	type card struct {
		ID      int64
		Version int64 `json:"current_version_id"`
		Subtype string
	}
	type page struct {
		Tasks    []card
		Options  []db.OGEMathSubtypeOption `json:"subtype_options"`
		Subtypes []string
		Next     *int64 `json:"next_before_id"`
	}
	get := func(path string) page {
		var p page
		decoded(t, f.json("GET", "/teacher/tasks?"+path, token, nil, 200), &p)
		return p
	}
	year := 2977
	add := func(n int, metadata map[string]any) {
		i := len(f.tasks)
		r, err := f.store.AddTask(t.Context(), &db.Task{SourceURL: fmt.Sprintf("https://example.invalid/subtypes/%d/%d", f.teacher.ID, i),
			SourceSite: "fixture", Subject: "math", ExamType: "oge", Year: year, TaskNumber: n, TaskType: "short_answer",
			Metadata: metadata, ContentText: fmt.Sprintf("Fixture %d", i), Answer: "1"})
		if err != nil {
			t.Fatal(err)
		}
		f.tasks = append(f.tasks, r.TaskID)
	}
	for n := 1; n <= 5; n++ {
		add(n, map[string]any{"subtype": fmt.Sprintf("01 Дороги → 01.01 Дороги-%d", n)})
		add(n, map[string]any{"subtype": fmt.Sprintf("Шины → Шины-%d", n+9)})
	}
	for _, k := range []int{1, 10, 2, 9} {
		add(14, map[string]any{"subtype": fmt.Sprintf("ФИПИ → №14. Тип %d", k)})
	}
	for n := 6; n <= 25; n++ {
		for _, suffix := range []string{"А", "Б"} {
			add(n, map[string]any{"section_title": fmt.Sprintf("ФИПИ №%d → 01.01 Раздел → %s", n, suffix)})
		}
	}
	add(25, map[string]any{"section_title": "ФИПИ №25 → 01.01 Раздел → А"})
	opts := map[string][]int{}
	var types []string
	for _, o := range get("view=oge-subtypes").Options {
		if strings.HasPrefix(o.Name, "Задание 14 · тип ") {
			types = append(types, o.Name)
		}
		opts[o.Name] = o.Numbers
	}
	if !slices.Equal(opts["1–5 · Шины"], []int{1, 2, 3, 4, 5}) || !slices.Equal(types, []string{"Задание 14 · тип 1", "Задание 14 · тип 2", "Задание 14 · тип 9", "Задание 14 · тип 10"}) {
		t.Fatalf("incorrect families or type order: %v %v", opts, types)
	}
	if !slices.Equal(opts["1–5 · Дороги"], []int{1, 2, 3, 4, 5}) {
		t.Fatal(opts)
	}
	for n := 6; n <= 25; n++ {
		for _, suffix := range []string{"А", "Б"} {
			name := fmt.Sprintf("Задание %d · Раздел → %s", n, suffix)
			if !slices.Equal(opts[name], []int{n}) {
				t.Fatalf("missing facet %q for №%d", name, n)
			}
		}
	}
	q := fmt.Sprintf("view=catalog&subject=math&exam_type=oge&year=%d&sort=subtype&limit=1&subtype=", year)
	family := get(q + url.QueryEscape("1–5 · Дороги"))
	if len(family.Tasks) != 1 || family.Tasks[0].Subtype != "1–5 · Дороги" || family.Next == nil {
		t.Fatal(family)
	}
	name := "Задание 25 · Раздел → А"
	first := get(q + url.QueryEscape(name))
	if len(first.Tasks) != 1 || first.Tasks[0].Subtype != name || first.Next == nil || !slices.Contains(first.Subtypes, name) {
		t.Fatal(first)
	}
	last := get(q + url.QueryEscape(name) + fmt.Sprintf("&before_id=%d", *first.Next))
	if len(last.Tasks) != 1 || last.Tasks[0].Subtype != name || last.Tasks[0].ID == first.Tasks[0].ID || last.Next != nil {
		t.Fatal(last)
	}

	for _, pattern := range []string{"POST /api/v1/teacher/worksheets/draft", "GET /api/v1/teacher/worksheets/{id}/draft"} {
		f.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) { worksheetDraft(w, r, f.store, f.account.sessions) })
	}
	var draft struct{ ID int64 }
	var revision int64
	ids := []int64{family.Tasks[0].Version, first.Tasks[0].Version, last.Tasks[0].Version}
	items := []db.DraftItem{}
	for _, id := range ids {
		items = append(items, db.DraftItem{TaskVersionID: id, MaxScore: "1.00"})
	}
	decoded(t, f.json("POST", "/teacher/worksheets/draft", token, db.SaveDraftInput{Title: "Subtype fixture", Subject: "math", MaxAttempts: 1, ExpectedRevision: &revision, Items: items}, 201), &draft)
	var editor struct {
		Tasks []struct {
			Version int64 `json:"task_version_id"`
		}
	}
	decoded(t, f.json("GET", fmt.Sprintf("/teacher/worksheets/%d/draft", draft.ID), token, nil, 200), &editor)
	if len(editor.Tasks) != len(ids) {
		t.Fatal(editor)
	}
	for i, task := range editor.Tasks {
		if task.Version != ids[i] {
			t.Fatalf("lost selected version: %v", editor)
		}
	}
}
