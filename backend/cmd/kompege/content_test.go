package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
)

type testTransport func(*http.Request) (*http.Response, error)

func (f testTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestSaveTaskMaterials(t *testing.T) {
	client := &http.Client{Transport: testTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() != "https://kompege.ru/files/input.txt" {
			t.Fatalf("неожиданный источник файла: %s", req.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("8\n13\n"))}, nil
	})}
	task, err := prepareDBTask(5, KompegeTask{
		Number: 24, Key: "8",
		Text:  `<p>Текст <img src="data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+j8K8AAAAASUVORK5CYII=" /></p>`,
		Files: []json.RawMessage{json.RawMessage(`{"name":"input.txt","url":"/files/input.txt"}`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	materials, err := saveTaskMaterials(context.Background(), client, root, 5, task)
	if err != nil {
		t.Fatal(err)
	}
	if len(materials) != 2 || materials[0].mime != "image/png" || materials[1].mime != "text/plain" {
		t.Fatalf("ожидались изображение и текстовый файл: %+v", materials)
	}
	for i, want := range [][]byte{{0x89, 'P', 'N', 'G'}, []byte("8\n13\n")} {
		path := materials[i].filePath
		if !filepath.IsLocal(filepath.FromSlash(path)) {
			t.Fatalf("путь должен быть относительным: %q", path)
		}
		got, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		if err != nil || !bytes.HasPrefix(got, want) {
			t.Fatalf("файл %q потерян или повреждён: %v", path, err)
		}
	}
}

func TestMaterialRedirectCannotLeaveSource(t *testing.T) {
	client := &http.Client{Transport: testTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host != "kompege.ru" {
			t.Fatalf("внешний адрес получил запрос: %s", req.URL.Host)
		}
		return &http.Response{
			StatusCode: http.StatusFound,
			Header:     http.Header{"Location": {"https://example.org/file.txt"}},
			Body:       io.NopCloser(strings.NewReader("")),
		}, nil
	})}
	_, err := materialData(context.Background(), client, "https://kompege.ru/files/input.txt")
	if err == nil || !strings.Contains(err.Error(), "перенаправление") {
		t.Fatalf("внешнее перенаправление должно быть отклонено: %v", err)
	}
}

func TestPrepareExamSubtaskPreservesCommonPrompt(t *testing.T) {
	parent := KompegeTask{ID: 31516, Number: 19, Text: "<p>Правила игры.</p>", Key: "19",
		SubTasks: []SubTask{{Number: 20, Text: "<p>Второй ход.</p>", Key: "42"}}}
	task, err := prepareExamTask(parent, 20)
	if err != nil {
		t.Fatal(err)
	}
	if task.Metadata["related_block_id"] != "https://kompege.ru/api/v1/task/31516" || task.Metadata["related_block_common_text"] != "Правила игры." {
		t.Fatal("missing block provenance", task.Metadata)
	}
	if task.TaskNumber != 20 || task.Answer != "42" ||
		task.Metadata["exam_part"] != 1 ||
		task.SourceURL != "https://kompege.ru/api/v1/task/31516#20" ||
		!strings.Contains(task.ContentText, "Правила игры.") || !strings.Contains(task.ContentText, "Второй ход.") {
		t.Fatalf("потеряна часть условия, ответа или происхождение подзадания")
	}
}

func TestPreparePracticalTaskUsesSeparateBoard(t *testing.T) {
	task, err := prepareExamTask(KompegeTask{ID: 1, Number: 24, Text: "<p>Условие</p>", Key: "42"}, 24)
	if err != nil {
		t.Fatal(err)
	}
	if task.Metadata["exam_part"] != 2 {
		t.Fatalf("для №24 ожидалась отдельная доска")
	}
}

func TestExtractTables(t *testing.T) {
	source := `<table><tr><th colspan="2">F</th></tr><tr><td></td><td>0</td></tr></table>`
	tables, err := extractTables(cleanHTML(source))
	if err != nil {
		t.Fatal(err)
	}
	if len(tables) != 1 || len(tables[0].Rows) != 2 {
		t.Fatalf("таблица повреждена: %+v", tables)
	}
	if tables[0].Rows[0][0].Colspan != 2 {
		t.Fatal("colspan потерян")
	}
	if tables[0].Rows[1][0].Text != "" || tables[0].Rows[1][1].Text != "0" {
		t.Fatal("пустые ячейки не сохранены")
	}
}

func TestSubtaskWithoutDifficulty(t *testing.T) {
	parts, err := prepareSubtasks([]SubTask{{Number: 20, Text: "<p>Условие</p>", Key: "42"}})
	if err != nil {
		t.Fatal(err)
	}
	if parts[0]["difficulty"] != nil {
		t.Fatal("сложность должна быть null")
	}
}

func TestInlineImagePreserved(t *testing.T) {
	// Небольшой Base64 в допустимом формате: проверяем именно сохранение данных,
	// а не распознавание текста на изображении.
	source := `<p>Схема <img src="data:image/png;base64,` +
		`iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+j8K8AAAAASUVORK5CYII="/></p>`
	cleaned, images, err := prepareHTML(source)
	if err != nil {
		t.Fatal(err)
	}
	if len(images) != 1 || !strings.Contains(cleaned, "data:image/png;base64,") {
		t.Fatalf("встроенная картинка потеряна: html=%q, images=%d", cleaned, len(images))
	}
	if isImageOnly(htmlToText(cleaned)) {
		t.Fatal("смешанное условие не должно считаться картинкой без текста")
	}
}

func TestImageOnly(t *testing.T) {
	if !isImageOnly("[изображение]") {
		t.Fatal("чисто графическое условие должно идти в карантин")
	}
	if isImageOnly("Текст [изображение]") {
		t.Fatal("смешанное условие нельзя пропускать")
	}
}

func TestInvalidFiles(t *testing.T) {
	_, err := prepareFiles([]json.RawMessage{json.RawMessage(`""`)})
	if err == nil {
		t.Fatal("пустой URL файла должен выявляться")
	}
}

func TestSourceProvenance(t *testing.T) {
	if sourceYear("Демоверсия 2027") != 2027 {
		t.Fatal("не извлечён год демоверсии")
	}
	if sourceYear("Автор Иван Иванов") != 0 {
		t.Fatal("год без доказательств выдуман")
	}
	task, err := prepareDBTask(31499, KompegeTask{
		Number: 2, Text: "<p>Условие</p>", Key: "yxzw",
		Comment: "Демоверсия 2027", UserID: "vk_123",
	})
	if err != nil {
		t.Fatal(err)
	}
	if task.Year != 2027 || task.Metadata["source_comment"] != "Демоверсия 2027" ||
		task.Metadata["source_uploader_id"] != "vk_123" {
		t.Fatal("потерян источник")
	}
}

func TestMissingAnswerRejected(t *testing.T) {
	task := KompegeTask{Number: 2, Text: "<p>Условие</p>"}
	prepared, err := prepareDBTask(10, task)
	if err != nil {
		t.Fatal(err)
	}
	if taskQualityProblem(task, prepared) == "" {
		t.Fatal("пустой ответ нельзя считать нормальным")
	}
}

func TestPreparePublicBlock(t *testing.T) {
	source := KompegeTask{ID: 91, Number: 19, Text: "Rules", Key: "1", SubTasks: []SubTask{{Number: 20, Text: "Part A", Key: "2"}, {Number: 21, Text: "Part B", Key: "3"}}}
	tasks, err := prepareBlock(source)
	if err != nil || len(tasks) != 3 || tasks[1].Answer != "2" || !strings.HasSuffix(tasks[2].SourceURL, "/91#21") {
		t.Fatalf("incomplete block: %v %v", tasks, err)
	}
	source.Hidden = true
	if _, err := prepareBlock(source); err == nil {
		t.Fatal("hidden block accepted")
	}
}

func TestCatalogSnapshot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "refs.txt")
	write := func(data string) {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, bad := range []string{"", "32:20", "10\n10", "32:22", "0", "12:", "32:21:20"} {
		write(bad)
		if _, err := loadCatalogRefs(path); err == nil {
			t.Fatalf("invalid snapshot accepted: %q", bad)
		}
	}
	write("\ufeff91\r\n91:20\r\n91:21\r\n")
	refs, err := loadCatalogRefs(path)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: testTransport(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`[{"taskId":91,"number":19,"key":"1","text":"Game","subTask":[{"number":20,"key":"2","text":"part 20"},{"number":21,"key":"3","text":"part 21"}]},{"taskId":92,"number":19,"text":"not selected","key":""}]`))}, nil
	})}
	check := func(refs catalogRefs) error {
		return readCatalog(context.Background(), client, nil, "", []int{19}, refs, &db.ImportReport{})
	}
	if err := check(refs); err != nil {
		t.Fatal(err)
	}
	if check(catalogRefs{91: {0: true, 20: true}}) == nil {
		t.Fatal("changed block accepted")
	}
	if check(catalogRefs{93: {0: true}}) == nil {
		t.Fatal("missing ID ignored")
	}
}

type catalogTestStore struct {
	saved []string
	err   error
}

func (s *catalogTestStore) ImportTasks(_ context.Context, batch []db.TaskImport) ([]db.AddTaskResult, error) {
	if s.err != nil {
		return nil, s.err
	}
	results := make([]db.AddTaskResult, len(batch))
	for i, entry := range batch {
		s.saved = append(s.saved, entry.Task.SourceURL)
		results[i] = db.AddTaskResult{WasCreated: true, VersionNum: 1}
	}
	return results, nil
}

func TestCatalogMaterialFailures(t *testing.T) {
	for _, tc := range []struct {
		name, filename, body string
		code                 int
		fatal                bool
	}{
		{"wrong xls", "18.xls", "PK\x03\x04workbook", 200, false},
		{"wrong doc", "10.doc", `{\rtf1 text}`, 200, false},
		{"missing", "a.txt", "", 404, false},
		{"forbidden", "a.txt", "", 403, true},
		{"rate limit", "a.txt", "", 429, true},
		{"source down", "a.txt", "", 503, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &catalogTestStore{}
			report := &db.ImportReport{}
			client := &http.Client{Transport: testTransport(func(r *http.Request) (*http.Response, error) {
				code, body := tc.code, tc.body
				if r.URL.Path == "/api/v1/task/number/18" {
					code = 200
					body = `[{"taskId":782,"number":18,"text":"First","key":"1","files":[{"name":"` + tc.filename + `","url":"/files/item"}]},{"taskId":726,"number":18,"text":"Next","key":"2"}]`
				}
				return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body))}, nil
			})}
			err := readCatalog(context.Background(), client, store, t.TempDir(), []int{18}, catalogRefs{782: {0: true}, 726: {0: true}}, report)
			if (err != nil) != tc.fatal || report.Errors != 1 || len(report.Details) != 1 || report.Details[0].Ref != "782" {
				t.Fatalf("unexpected result: %v %+v", err, report)
			}
			if tc.fatal {
				if len(store.saved) != 0 || report.Added != 0 {
					t.Fatal("continued after fatal error")
				}
			} else if report.Added != 1 || len(store.saved) != 1 || !strings.HasSuffix(store.saved[0], "/726") || !strings.Contains(report.Details[0].Reason, "file_1") {
				t.Fatalf("wrong block or missing reason: %v %+v", store.saved, report)
			}
		})
	}
}

func TestReadMaterialLimit(t *testing.T) {
	for _, declared := range []int64{-1, 2, 4} {
		body := strings.NewReader("123456789")
		if data, err := readMaterial(body, declared, 4); err == nil || data != nil || body.Len() != 4 {
			t.Fatalf("declared %d: unexpected bytes read or oversize accepted: %q, %v", declared, data, err)
		}
	}
	if data, err := readMaterial(strings.NewReader("1234"), 4, 4); err != nil || string(data) != "1234" {
		t.Fatalf("rejected file at limit: %q, %v", data, err)
	}
	if _, err := readMaterial(strings.NewReader(""), -1, 4); err == nil {
		t.Fatal("empty file accepted")
	}
}

func TestCatalogSkipsOversizeWithoutDownloading(t *testing.T) {
	store := &catalogTestStore{}
	report := &db.ImportReport{}
	body := strings.NewReader("unread")
	client := &http.Client{Transport: testTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/api/v1/task/number/24" {
			rows := `[{"taskId":587,"number":24,"text":"First","key":"1","files":[{"name":"24.txt","url":"/files/item"}]},{"taskId":505,"number":24,"text":"Next","key":"2"}]`
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(rows))}, nil
		}
		return &http.Response{StatusCode: 200, ContentLength: 50084031, Body: io.NopCloser(body)}, nil
	})}
	err := readCatalog(context.Background(), client, store, t.TempDir(), []int{24}, catalogRefs{587: {0: true}, 505: {0: true}}, report)
	if err != nil || body.Len() != len("unread") || len(store.saved) != 1 || !strings.HasSuffix(store.saved[0], "/505") {
		t.Fatalf("oversize attachment was read or blocked the next task: %v %v", err, store.saved)
	}
	if len(report.Details) != 1 || report.Details[0].Ref != "587" || !strings.Contains(report.Details[0].Reason, "50084031") {
		t.Fatalf("missing source size in import report: %+v", report)
	}
}

func TestCatalogRejectsWholeGameAndKeepsSnapshotStrict(t *testing.T) {
	client := &http.Client{Transport: testTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/api/v1/task/number/19" {
			t.Fatalf("unexpected request %s", r.URL)
		}
		body := `[{"taskId":91,"number":19,"key":"1","text":"Game","subTask":[{"number":20,"key":"2","text":"part 20"},{"number":21,"key":"3","text":"part 21 <img src='https://example.org/a.png'>"}]},{"taskId":92,"number":19,"text":"Next","key":"1"}]`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	store := &catalogTestStore{}
	report := &db.ImportReport{}
	refs := catalogRefs{91: {0: true, 20: true, 21: true}, 92: {0: true}, 93: {0: true}}
	err := readCatalog(context.Background(), client, store, t.TempDir(), []int{19}, refs, report)
	if err == nil || report.Errors != 2 || report.Details[0].Ref != "91" || report.Details[1].Ref != "93" || len(store.saved) != 1 || !strings.HasSuffix(store.saved[0], "/92") {
		t.Fatalf("expected rejected game, saved successor and missing ID failure: %v %+v %v", err, report, store.saved)
	}
}

func TestCatalogStopsOnDatabaseError(t *testing.T) {
	client := &http.Client{Transport: testTransport(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`[{"taskId":1,"number":18,"text":"First","key":"1"},{"taskId":2,"number":18,"text":"Next","key":"2"}]`))}, nil
	})}
	report := &db.ImportReport{}
	err := readCatalog(context.Background(), client, &catalogTestStore{err: io.ErrUnexpectedEOF}, t.TempDir(), []int{18}, nil, report)
	if err == nil || report.Errors != 1 || report.Details[0].Ref != "1" {
		t.Fatalf("expected immediate failure: %v %+v", err, report)
	}
}
