package db

import (
	"context"
	"fmt"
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

// ListTaskCatalog returns the current versions in descending task ID order.
// Zero exactID and beforeID mean that the corresponding restriction is omitted.
func (db *DB) ListTaskCatalog(ctx context.Context, filter TaskFilter, exactID, beforeID int64) (TaskCatalogPage, error) {
	if exactID < 0 || beforeID < 0 || (exactID != 0 && beforeID != 0) {
		return TaskCatalogPage{}, ErrValidation
	}
	limit := taskReadLimit(filter.Limit)
	tasks, err := db.queryFilteredTasks(ctx, filter, `
		AND ($5::bigint = 0 OR t.id = $5)
		AND ($6::bigint = 0 OR t.id < $6)
		AND ($7 = '' OR t.exam_type = $7)
		AND ($8 = '' OR `+taskDifficultySQL+` = $8)
		ORDER BY t.id DESC
		LIMIT $9
	`, exactID, beforeID, filter.ExamType, filter.Difficulty, limit+1)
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
