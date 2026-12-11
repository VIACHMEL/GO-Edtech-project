package db

import (
	"context"
	"fmt"
	"regexp"
	"strings"
)

const filteredTasksSQL = `
	SELECT ` + selectTaskColumns + `
	FROM tasks t
	JOIN task_versions v ON t.current_version_id = v.id
	WHERE ($1 = '' OR t.subject = $1)
		AND ($2 = 0 OR t.year = $2)
		AND ($3 = 0 OR t.task_number = $3)
		AND ($4 = '' OR t.task_type = $4)
`

type TaskCatalogPage struct {
	Tasks        []*Task
	NextBeforeID *int64
}

// ListTasks selects a random set of tasks that match the filter.
func (db *DB) ListTasks(ctx context.Context, filter TaskFilter) ([]*Task, error) {
	return db.queryFilteredTasks(ctx, filter, "ORDER BY RANDOM() LIMIT $5", taskReadLimit(filter.Limit))
}

const catalogDifficultyRank = `CASE (` + taskDifficultySQL + `)
	WHEN 'base' THEN 1 WHEN 'advanced' THEN 2 WHEN 'high' THEN 3 ELSE 4 END`

const rawCatalogSubtype = `COALESCE(
	NULLIF(left(btrim(CASE WHEN jsonb_typeof(t.metadata->'subtype')='string' THEN t.metadata->>'subtype' END), 200), ''),
	NULLIF(left(btrim(CASE WHEN jsonb_typeof(t.metadata->'section_title')='string' THEN t.metadata->>'section_title' END), 200), ''),
	'')`

const sourceTypeFields = `№[[:space:]]*([0-9]+)[[:space:]]*[.][[:space:]]*тип[[:space:]]*([0-9]+)([^→]*)$`
const sourceOrdinal = `^[0-9]+([.][0-9]+)*[.)]?[[:space:]]+`

var fipiType = regexp.MustCompile(`(?i)` + sourceTypeFields)
var ordinal = regexp.MustCompile(sourceOrdinal)
var familySequence = regexp.MustCompile(`[-–][[:space:]]*[0-9]+$`)

// The same rules are used for both SQL facets/filtering and returned card labels.
const catalogSubtype = `CASE
    WHEN ` + rawCatalogSubtype + ` ~* '` + sourceTypeFields + `' THEN
        btrim(regexp_replace(` + rawCatalogSubtype + `, '^.*` + sourceTypeFields + `', 'Задание \1 · тип \2\3', 'i'))
    WHEN t.task_number BETWEEN 1 AND 5 AND ` + rawCatalogSubtype + `<>'' THEN
        '1–5 · ' || btrim(regexp_replace(regexp_replace(btrim(split_part(` + rawCatalogSubtype + `,'→',1)), '` + sourceOrdinal + `', ''), '[-–][[:space:]]*[0-9]+$', ''))
    WHEN ` + rawCatalogSubtype + ` LIKE '%→%' AND ` + rawCatalogSubtype + ` ILIKE '%фипи%' THEN
        'Задание ' || t.task_number::text || ' · ' || btrim(regexp_replace(btrim(substr(` + rawCatalogSubtype + `, strpos(` + rawCatalogSubtype + `, '→') + 1)),'` + sourceOrdinal + `',''))
    ELSE ` + rawCatalogSubtype + ` END `

func OGEMathSubtype(task *Task) string {
	if task.Subject != "math" || task.ExamType != "oge" {
		return ""
	}
	for _, field := range []string{"subtype", "section_title"} {
		value, _ := task.Metadata[field].(string)
		if value = strings.Trim(value, " "); value != "" {
			runes := []rune(value)
			raw := string(runes[:min(200, len(runes))])
			if m := fipiType.FindStringSubmatch(raw); m != nil {
				return strings.TrimSpace("Задание " + m[1] + " · тип " + m[2] + m[3])
			}
			if task.TaskNumber >= 1 && task.TaskNumber <= 5 {
				family := ordinal.ReplaceAllString(strings.TrimSpace(strings.SplitN(raw, "→", 2)[0]), "")
				return "1–5 · " + strings.TrimSpace(familySequence.ReplaceAllString(family, ""))
			}
			if _, leaf, ok := strings.Cut(raw, "→"); ok && strings.Contains(strings.ToLower(raw), "фипи") {
				return fmt.Sprintf("Задание %d · %s", task.TaskNumber, ordinal.ReplaceAllString(strings.TrimSpace(leaf), ""))
			}
			return raw
		}
	}
	return ""
}

func (db *DB) ListOGEMathSubtypes(ctx context.Context, number int) ([]string, error) {
	rows, err := db.Pool.Query(ctx, `SELECT DISTINCT `+catalogSubtype+` AS subtype
	FROM tasks t WHERE t.subject='math' AND t.exam_type='oge' AND t.current_version_id IS NOT NULL
	AND ($1=0 OR t.task_number=$1) AND `+catalogSubtype+`<>'' ORDER BY subtype`, number)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	values := []string{}
	for rows.Next() {
		var title string
		if err := rows.Scan(&title); err != nil {
			return nil, err
		}
		values = append(values, title)
	}
	return values, rows.Err()
}

type OGEMathSubtypeOption struct {
	Name    string `json:"name"`
	Numbers []int  `json:"numbers"`
}

func (db *DB) ListOGEMathSubtypeOptions(ctx context.Context) ([]OGEMathSubtypeOption, error) {
	rows, err := db.Pool.Query(ctx, `SELECT subtype,array_agg(DISTINCT task_number ORDER BY task_number)
 FROM (SELECT `+catalogSubtype+` AS subtype,task_number FROM tasks t
 WHERE t.subject='math' AND t.exam_type='oge' AND t.current_version_id IS NOT NULL AND t.task_number>0) options
 WHERE subtype<>'' GROUP BY subtype ORDER BY subtype`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]OGEMathSubtypeOption, 0)
	for rows.Next() {
		var option OGEMathSubtypeOption
		if err := rows.Scan(&option.Name, &option.Numbers); err != nil {
			return nil, err
		}
		result = append(result, option)
	}
	return result, rows.Err()
}

// ListTaskCatalog filters and orders the current versions before paging.
// A nonzero beforeID identifies the last task on the preceding page.
func (db *DB) ListTaskCatalog(ctx context.Context, filter TaskFilter, exactID, beforeID int64) (TaskCatalogPage, error) {
	if exactID < 0 || beforeID < 0 || (exactID != 0 && beforeID != 0) {
		return TaskCatalogPage{}, ErrValidation
	}
	cursor := `t.id < $6`
	order := `t.id DESC`
	switch filter.Sort {
	case "", "id":
	case "number":
		cursor = `(t.task_number, -t.id) > (SELECT t.task_number, -t.id FROM tasks t WHERE t.id = $6)`
		order = `t.task_number ASC, t.id DESC`
	case "difficulty_asc":
		cursor = `(` + catalogDifficultyRank + `, -t.id) > (SELECT ` + catalogDifficultyRank + `, -t.id FROM tasks t WHERE t.id = $6)`
		order = catalogDifficultyRank + ` ASC, t.id DESC`
	case "difficulty_desc":
		cursor = `(` + catalogDifficultyRank + `, t.id) < (SELECT ` + catalogDifficultyRank + `, t.id FROM tasks t WHERE t.id = $6)`
		order = catalogDifficultyRank + ` DESC, t.id DESC`
	case "added":
		cursor = `(t.created_at, t.id) < (SELECT t.created_at, t.id FROM tasks t WHERE t.id = $6)`
		order = `t.created_at DESC, t.id DESC`
	case "subtype":
		if filter.Subject != "math" || filter.ExamType != "oge" {
			return TaskCatalogPage{}, ErrValidation
		}
		key := `(` + catalogSubtype + ` = ''), ` + catalogSubtype + `, t.task_number, -t.id`
		cursor = `(` + key + `) > (SELECT ` + key + ` FROM tasks t WHERE t.id = $6)`
		order = key
	default:
		return TaskCatalogPage{}, ErrValidation
	}
	limit := taskReadLimit(filter.Limit)
	tasks, err := db.queryFilteredTasks(ctx, filter, `
		AND ($5::bigint = 0 OR t.id = $5)
		AND ($6::bigint = 0 OR `+cursor+`)
		AND ($7 = '' OR t.exam_type = $7)
		AND ($8 = '' OR `+taskDifficultySQL+` = $8)
		AND ($10 = '' OR `+catalogSubtype+` = $10)
		ORDER BY `+order+`
		LIMIT $9
	`, exactID, beforeID, filter.ExamType, filter.Difficulty, limit+1, filter.Subtype)
	if err != nil {
		return TaskCatalogPage{}, err
	}
	page := TaskCatalogPage{Tasks: tasks}
	if len(tasks) > limit {
		page.Tasks = tasks[:limit]
		page.NextBeforeID = &page.Tasks[limit-1].ID
	}
	return page, nil
}

func taskReadLimit(limit int) int {
	if limit <= minFilterLimit || limit > maxFilterLimit {
		return defaultTaskLimit
	}
	return limit
}

func (db *DB) queryFilteredTasks(ctx context.Context, filter TaskFilter, orderAndPageSQL string, extra ...any) ([]*Task, error) {
	args := append([]any{filter.Subject, filter.Year, filter.TaskNumber, filter.TaskType}, extra...)
	rows, err := db.Pool.Query(ctx, filteredTasksSQL+orderAndPageSQL, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to list tasks: %w", err)
	}
	defer rows.Close()
	return rowsToTasks(rows)
}
