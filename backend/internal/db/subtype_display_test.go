package db

import "testing"

func TestGroupedOGENames(t *testing.T) {
	for _, pair := range []struct {
		n            int
		source, want string
	}{
		{3, "01 Дороги → 01.01 Дороги-1", "1–5 · Дороги"},
		{10, "Задачи №10 из банка ФИПИ → №10. Тип 10 (новый)", "Задание 10 · тип 10 (новый)"},
		{2, "Дороги → Дороги-10", "1–5 · Дороги"},
		{10, "01 Задачи №10 из банка ФИПИ → 01.01 №10. Тип 1", "Задание 10 · тип 1"},
		{19, "01 Задачи №19 из банка ФИПИ → 01.01 Один ответ", "Задание 19 · Один ответ"},
		{2, "Планы → Квартиры-1", "1–5 · Планы"},
		{1, "Шины → Шины-10", "1–5 · Шины"},
		{5, "Шины-20", "1–5 · Шины"},
		{3, "Листы бумаги", "1–5 · Листы бумаги"},
		{4, "Дороги 4", "1–5 · Дороги"},
		{12, "Формулы", "Формулы"},
	} {
		task := &Task{Subject: "math", ExamType: "oge", TaskNumber: pair.n}
		task.Metadata = map[string]any{"subtype": pair.source}
		if got := OGEMathSubtype(task); got != pair.want {
			t.Errorf("%s: got %q; want %q", pair.source, got, pair.want)
		}
	}
}

func TestExamPartPrecedesLegacyFormatSQL(t *testing.T) {
	f := newBlock1Fixture(t)
	for _, tc := range []struct {
		sub, exam            string
		number               int
		tag, reference, want string
	}{
		{"math", "oge", 12, "manual", "12,5", "short_answer"},
		{"math", "oge", 12, "manual", "несколько способов", "manual"},
		{"math", "oge", 12, "manual", "", "manual"},
		{"math", "oge", 20, "short_answer", "42", "manual"},
		{"math", "oge", 25, "short_answer", "42", "manual"},
		{"informatics", "ege", 25, "short_answer", "42", "short_answer"},
	} {
		var got string
		err := f.pool.QueryRow(f.ctx, `WITH tasks AS(SELECT 1 AS id,$1::text AS subject,$2::text AS exam_type,$3::int AS task_number),task_versions AS(SELECT 2 AS id,1 AS task_id),i AS(SELECT 2 AS task_version_id,$4::text AS task_type_snapshot,$5::text AS answer_snapshot) SELECT `+effectiveGradingType+` FROM i`, tc.sub, tc.exam, tc.number, tc.tag, tc.reference).Scan(&got)
		if err != nil || got != tc.want {
			t.Fatalf("%+v: %s (%v)", tc, got, err)
		}
	}
}
