package db

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

const taskDifficultySQL = `CASE WHEN t.metadata->>'difficulty' IN ('base','advanced','high')
	THEN t.metadata->>'difficulty' ELSE 'unknown' END`

func TaskDifficulty(task *Task) string {
	value, _ := task.Metadata["difficulty"].(string)
	switch value {
	case "base", "advanced", "high":
		return value
	default:
		return "unknown"
	}
}

type TaskRequirement struct {
	TaskNumber int    `json:"task_number"`
	Difficulty string `json:"difficulty"`
	Count      int    `json:"count"`
}

type TaskPickRequest struct {
	Subject        string            `json:"subject"`
	ExamType       string            `json:"exam_type"`
	Requirements   []TaskRequirement `json:"requirements"`
	ExcludeTaskIDs []int64           `json:"exclude_task_ids"`
}

type TaskPickGroup struct {
	TaskRequirement
	Tasks   []*Task
	Missing int
}

func (input TaskPickRequest) validate() error {
	if (input.Subject != "math" && input.Subject != "informatics") ||
		(input.ExamType != "ege" && input.ExamType != "oge") ||
		len(input.Requirements) == 0 || len(input.Requirements) > 100 || len(input.ExcludeTaskIDs) > 200 {
		return ErrValidation
	}
	total := 0
	for _, r := range input.Requirements {
		if r.TaskNumber < 1 || r.TaskNumber > 1000 || r.Count < 1 || r.Count > 100 {
			return ErrValidation
		}
		switch r.Difficulty {
		case "", "base", "advanced", "high", "unknown":
		default:
			return ErrValidation
		}
		total += r.Count
	}
	if total > 100 {
		return ErrValidation
	}
	for _, id := range input.ExcludeTaskIDs {
		if id <= 0 {
			return ErrValidation
		}
	}
	return nil
}

// PickTaskGroups samples distinct current versions. Specific levels are
// allocated before wildcard groups, while groups retain the request order.
func (db *DB) PickTaskGroups(ctx context.Context, input TaskPickRequest) ([]TaskPickGroup, error) {
	if err := input.validate(); err != nil {
		return nil, err
	}
	tx, err := db.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	const query = `SELECT ` + selectTaskColumns + ` FROM tasks t
		JOIN task_versions v ON t.current_version_id = v.id
		WHERE t.subject = $1 AND t.exam_type = $2 AND t.task_number = $3
			AND ($4 = '' OR ` + taskDifficultySQL + ` = $4)
			AND NOT (t.id = ANY($5::bigint[]))
		ORDER BY RANDOM() LIMIT $6`
	exclude := append(make([]int64, 0, len(input.ExcludeTaskIDs)+100), input.ExcludeTaskIDs...)
	groups := make([]TaskPickGroup, len(input.Requirements))
	linked, err := pickLinked(ctx, tx, input, groups, exclude)
	if err != nil {
		return nil, err
	}
	for _, wildcard := range []bool{false, true} {
		for i, r := range input.Requirements {
			if linked[r.TaskNumber] || (r.Difficulty == "") != wildcard {
				continue
			}
			rows, err := tx.Query(ctx, query, input.Subject, input.ExamType, r.TaskNumber, r.Difficulty, exclude, r.Count)
			if err != nil {
				return nil, fmt.Errorf("pick tasks for number %d: %w", r.TaskNumber, err)
			}
			tasks, err := rowsToTasks(rows)
			rows.Close()
			if err != nil {
				return nil, err
			}
			groups[i] = TaskPickGroup{TaskRequirement: r, Tasks: tasks, Missing: r.Count - len(tasks)}
			for _, t := range tasks {
				exclude = append(exclude, t.ID)
			}
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return groups, nil
}

// When several positions share a scenario, fill each round from one verified
// source block. Never backfill missing positions with unrelated questions.
func pickLinked(ctx context.Context, tx pgx.Tx, input TaskPickRequest, groups []TaskPickGroup, exclude []int64) (map[int]bool, error) {
	lo, hi := 19, 21
	if input.Subject == "math" && input.ExamType == "oge" {
		lo, hi = 1, 5
	} else if input.Subject != "informatics" || input.ExamType != "ege" {
		return nil, nil
	}
	linked := map[int]bool{}
	slots := map[int][]int{}
	for _, wildcard := range []bool{false, true} {
		for i, r := range input.Requirements {
			if r.TaskNumber < lo || r.TaskNumber > hi || (r.Difficulty == "") != wildcard {
				continue
			}
			linked[r.TaskNumber] = true
			groups[i] = TaskPickGroup{TaskRequirement: r, Missing: r.Count}
			for range r.Count {
				slots[r.TaskNumber] = append(slots[r.TaskNumber], i)
			}
		}
	}
	if len(linked) < 2 {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `SELECT `+selectTaskColumns+` FROM tasks t JOIN task_versions v ON v.id=t.current_version_id
 WHERE t.subject=$1 AND t.exam_type=$2 AND t.task_number BETWEEN $3 AND $4 ORDER BY random()`, input.Subject, input.ExamType, lo, hi)
	if err != nil {
		return nil, err
	}
	tasks, err := rowsToTasks(rows)
	rows.Close()
	if err != nil {
		return nil, err
	}
	blocks := verifiedBlocks(tasks, tasks)
	byID := map[int64]*Task{}
	for _, task := range tasks {
		byID[task.ID] = task
	}
	for _, id := range exclude {
		delete(byID, id)
	}
	for round := 0; ; round++ {
		want := map[int]int{}
		for number, indexes := range slots {
			if round < len(indexes) {
				want[number] = indexes[round]
			}
		}
		if len(want) == 0 {
			break
		}
		for _, task := range tasks {
			block, ok := blocks[task.ID]
			if !ok || block.Tasks[0].ID != task.ID {
				continue
			}
			matches := map[int]*Task{}
			for _, part := range block.Tasks {
				idx, needed := want[part.TaskNumber]
				candidate := byID[part.ID]
				if needed && candidate != nil && (groups[idx].Difficulty == "" || groups[idx].Difficulty == TaskDifficulty(candidate)) {
					matches[idx] = candidate
				}
			}
			if len(matches) != len(want) {
				continue
			}
			for idx, candidate := range matches {
				groups[idx].Tasks = append(groups[idx].Tasks, candidate)
				groups[idx].Missing--
				delete(byID, candidate.ID)
			}
			break
		}
	}
	return linked, nil
}
