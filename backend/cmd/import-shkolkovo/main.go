package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
)

type record struct {
	SourceURL   string         `json:"source_url"`
	SourceSite  string         `json:"source_site"`
	Subject     string         `json:"subject"`
	ExamType    string         `json:"exam_type"`
	TaskNumber  int            `json:"task_number"`
	TaskType    string         `json:"task_type"`
	ContentText string         `json:"content_text"`
	Answer      string         `json:"answer"`
	Solution    string         `json:"solution"`
	Metadata    map[string]any `json:"metadata"`
}

func run() error {
	file := flag.String("file", "", "JSON-файл с заданиями")
	write := flag.Bool("write", false, "записать задания в БД из DATABASE_URL")
	flag.Parse()
	if *file == "" {
		return fmt.Errorf("укажите --file")
	}
	if !*write {
		return importFile(context.Background(), *file, nil, nil)
	}
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return fmt.Errorf("для записи задайте DATABASE_URL")
	}
	ctx := context.Background()
	store, err := db.New(ctx, dsn)
	if err != nil {
		return err
	}
	defer store.Close()
	return store.TrackImport(ctx, "3.shkolkovo.online", func(report *db.ImportReport) error {
		return importFile(ctx, *file, store, report)
	})
}

func importFile(ctx context.Context, file string, store *db.DB, report *db.ImportReport) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	var records []record
	if err := json.Unmarshal(data, &records); err != nil {
		return fmt.Errorf("JSON: %w", err)
	}
	if len(records) == 0 {
		return fmt.Errorf("нет заданий для импорта")
	}
	tasks := make([]*db.Task, 0, len(records))
	for i, r := range records {
		u, err := url.Parse(r.SourceURL)
		if err != nil || u.Scheme != "https" || u.Hostname() != "3.shkolkovo.online" || r.SourceSite != "3.shkolkovo.online" || r.Subject != "math" || (r.ExamType != "oge" && r.ExamType != "ege") || r.TaskNumber < 1 || r.TaskNumber > 25 || strings.TrimSpace(r.ContentText) == "" || strings.TrimSpace(r.Answer) == "" {
			return invalidRecord(report, i+1, "Запись не соответствует контракту Школково")
		}
		if _, hasLocal := r.Metadata["local_images"]; hasLocal && store != nil {
			return invalidRecord(report, i+1, "Сначала загрузите изображения условия в доступное хранилище")
		}
		if _, hasLocal := r.Metadata["solution_local_images"]; hasLocal && store != nil {
			return invalidRecord(report, i+1, "Сначала загрузите изображения решения в доступное хранилище")
		}
		tasks = append(tasks, &db.Task{SourceURL: r.SourceURL, SourceSite: r.SourceSite, Subject: r.Subject, ExamType: r.ExamType, TaskNumber: r.TaskNumber, TaskType: r.TaskType, ContentText: r.ContentText, Answer: r.Answer, Solution: r.Solution, Metadata: r.Metadata})
	}
	if store == nil {
		fmt.Printf("Проверено заданий: %d. В БД ничего не записано.\n", len(tasks))
		return nil
	}
	results, err := store.AddTasksWithResults(ctx, tasks)
	if err != nil {
		return fmt.Errorf("сохранение заданий: %w", err)
	}
	for _, result := range results {
		report.Saved(result)
	}
	fmt.Printf("Обработано заданий: %d\n", len(tasks))
	return nil
}

func invalidRecord(report *db.ImportReport, row int, reason string) error {
	if report != nil {
		report.Issue(fmt.Sprintf("Строка %d", row), reason)
	}
	return fmt.Errorf("строка %d: %s", row, reason)
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "Ошибка:", err)
		os.Exit(1)
	}
}
