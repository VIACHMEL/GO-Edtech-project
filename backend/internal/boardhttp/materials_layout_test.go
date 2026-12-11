package boardhttp

import (
	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
	"strings"
	"testing"
)

func TestFormulaAndChartPreserveLineMeaning(t *testing.T) {
	for _, c := range []struct{ html, want string }{
		{"<p><img alt='Выражение для построения графика' class='formula'></p>", "task-formula"},
		{"<p><img class='task-formula' alt='Выражение для построения графика'></p>", "task-formula"},
		{"<p>Решите систему <img class='formula formula-system'></p>", "task-formula-system"},
		{"<p>Мощность <em><img></em> вычисляется в ваттах.</p>", "task-formula"},
		{"<p>Ответьте по таблице:<br><strong><img></strong></p>", "task-figure"},
		{"<p><img alt='Условие задания, стр. 4'></p>", "task-figure"},
		{"<p>На рисунке <img alt='схема дорог'> показана сеть.</p>", "task-figure"},
	} {
		p := PresentCondition(db.TaskCondition{HTML: c.html, Artifacts: []db.ConditionArtifact{{ID: 1, Key: "image_1", MIME: "image/png", Kind: db.ArtifactTypeImage}}}, "/safe/")
		if !strings.Contains(p.HTML, c.want) {
			t.Errorf("%s: %s", c.html, p.HTML)
		}
	}
}

func TestConditionRetainsDimensionsAndSourceDescription(t *testing.T) {
	got := PresentCondition(db.TaskCondition{HTML: `<p>Найдите <img class="formula" width="72" height="22" alt="x + 2">.</p>`, Artifacts: []db.ConditionArtifact{{ID: 1, Key: "image_1", MIME: "image/png", Kind: db.ArtifactTypeImage}}}, "/safe/")
	for _, part := range []string{`width="72" height="22"`, `alt="x + 2"`, "Найдите"} {
		if !strings.Contains(got.HTML, part) {
			t.Fatalf("missing %s in %s", part, got.HTML)
		}
	}
}
