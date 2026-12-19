package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
)

// Use the public bank lists. Do not probe gaps in source identifiers.
func catalog(ctx context.Context, client *http.Client, store blockStore, root string, archive bool, refs catalogRefs, report *db.ImportReport) error {
	var numbers []int
	for n := 1; n <= 27; n++ {
		if n != 20 && n != 21 {
			numbers = append(numbers, n)
		}
	}
	if archive {
		numbers = append(numbers, 103, 106, 109, 112, 113, 117, 122, 123, 127)
	}
	return readCatalog(ctx, client, store, root, numbers, refs, report)
}

// A snapshot selects complete source blocks. Keys are source IDs, not DB IDs.
type catalogRefs map[int]map[int]bool

func loadCatalogRefs(path string) (catalogRefs, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	refs := catalogRefs{}
	for i, line := range strings.Split(strings.TrimPrefix(string(raw), "\ufeff"), "\n") {
		ref := strings.TrimSpace(line)
		if ref == "" {
			continue
		}
		base, suffix, hasPart := strings.Cut(ref, ":")
		id, err := strconv.Atoi(base)
		if err != nil || id < 1 || strconv.Itoa(id) != base || hasPart && (suffix != "20" && suffix != "21") {
			return nil, fmt.Errorf("строка %d: нужен ID, ID:20 или ID:21", i+1)
		}
		part := 0
		if hasPart {
			part, _ = strconv.Atoi(suffix)
		}
		if refs[id] == nil {
			refs[id] = map[int]bool{}
		}
		if refs[id][part] {
			return nil, fmt.Errorf("строка %d: повтор %s", i+1, ref)
		}
		refs[id][part] = true
	}
	if len(refs) == 0 {
		return nil, fmt.Errorf("пустой список ID")
	}
	for id, parts := range refs {
		if !parts[0] {
			return nil, fmt.Errorf("нет основного задания %d для указанных частей", id)
		}
	}
	return refs, nil
}

func (refs catalogRefs) checkBlock(id int, tasks []*db.Task) error {
	if refs == nil {
		return nil
	}
	wanted := refs[id]
	if len(wanted) != len(tasks) {
		return fmt.Errorf("состав блока %d изменился", id)
	}
	for _, part := range tasks[1:] {
		if !wanted[part.TaskNumber] {
			return fmt.Errorf("неожиданная часть %d:%d", id, part.TaskNumber)
		}
	}
	return nil
}

func readCatalog(ctx context.Context, client *http.Client, store blockStore, root string, numbers []int, refs catalogRefs, report *db.ImportReport) error {
	seen := map[int]bool{}
	parts, valid, hidden := 0, 0, 0
	skippedMaterials := 0
	for i, n := range numbers {
		if i > 0 {
			time.Sleep(2 * time.Second)
		}
		var rows []KompegeTask
		if err := getSourceJSON(client, fmt.Sprintf("task/number/%d", n), &rows); err != nil {
			report.Issue(fmt.Sprintf("№%d", n), "Не удалось получить список")
			return fmt.Errorf("№%d: %w", n, err)
		}
		if len(rows) == 0 {
			return fmt.Errorf("пустая выдача №%d", n)
		}
		before := valid
		for _, source := range rows {
			if source.Hidden {
				hidden++
				continue
			}
			if source.ID < 1 || source.Number != n {
				return fmt.Errorf("неожиданный ID %d или номер %d в разделе %d", source.ID, source.Number, n)
			}
			if seen[source.ID] || (refs != nil && refs[source.ID] == nil) {
				continue
			}
			seen[source.ID] = true
			ref := fmt.Sprint(source.ID)
			tasks, err := prepareBlock(source)
			if err == nil {
				err = refs.checkBlock(source.ID, tasks)
			}
			if err != nil {
				report.Issue(ref, "Не прошла проверка состава, условия, ответа или материалов")
				fmt.Printf("Пропуск %s: %v\n", ref, err)
				continue
			}
			if store != nil {
				if err := importBlock(ctx, store, client, root, source.ID, tasks, report); err != nil {
					var invalid *invalidMaterial
					if errors.As(err, &invalid) {
						report.Issue(ref, invalid.reason)
						fmt.Printf("Пропуск блока %s: %s\n", ref, invalid.reason)
						skippedMaterials++
						continue
					}
					report.Issue(ref, "Ошибка записи блока или скачивания материалов")
					return fmt.Errorf("ID %d: %w", source.ID, err)
				}
			}
			parts += len(tasks) - 1
			valid += len(tasks)
		}
		fmt.Printf("№%d: записей источника %d, принято с частями %d\n", n, len(rows), valid-before)
	}
	var missing []int
	for id := range refs {
		if !seen[id] {
			missing = append(missing, id)
		}
	}
	sort.Ints(missing)
	for _, id := range missing {
		report.Issue(strconv.Itoa(id), "ID отсутствует в открытом каталоге")
		fmt.Printf("Отсутствует ID %d\n", id)
	}
	fmt.Printf("Отобрано открытых ID %d, принято %d (включая %d частей), скрытых %d, ошибок %d, запись в БД %t\n", len(seen), valid, parts, hidden, report.Errors, store != nil)
	// A completed pass with rejected materials is completed_with_errors.
	// Keep strict checks for missing IDs and changed snapshot blocks.
	if report.Errors > skippedMaterials && (store == nil || refs != nil) {
		return fmt.Errorf("каталог обработан с пропусками: %d", report.Errors)
	}
	return nil
}
