package db

import (
	"context"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

type RelatedTask struct {
	ID         int64  `json:"id"`
	TaskNumber int    `json:"task_number"`
	VersionID  int64  `json:"-"`
	Content    string `json:"-"`
}

type RelatedTaskBlock struct {
	CommonText string        `json:"common_text"`
	Tasks      []RelatedTask `json:"tasks"`
}

type taskBlockKey struct {
	site, subject, exam, id string
}

var kompegeTaskPath = regexp.MustCompile(`^/api/v1/task/[1-9][0-9]*$`)

// Only source provenance can establish a block; task numbers alone cannot.
func taskBlock(task *Task) (taskBlockKey, string, bool) {
	key := taskBlockKey{site: task.SourceSite, subject: task.Subject, exam: task.ExamType}
	if !(key.subject == "informatics" && key.exam == "ege" && task.TaskNumber >= 19 && task.TaskNumber <= 21) &&
		!(key.subject == "math" && key.exam == "oge" && task.TaskNumber >= 1 && task.TaskNumber <= 5) {
		return key, "", false
	}
	id, _ := task.Metadata["related_block_id"].(string)
	common, _ := task.Metadata["related_block_common_text"].(string)
	if id != "" {
		if strings.TrimSpace(id) != id || len(id) > 200 || strings.ContainsRune(id, 0) ||
			!utf8.ValidString(common) || utf8.RuneCountInString(common) > 30000 || strings.ContainsRune(common, 0) {
			return key, "", false
		}
		key.id = id
		return key, strings.TrimSpace(common), true
	}
	if key.site != "kompege.ru" || key.subject != "informatics" || key.exam != "ege" {
		return key, "", false
	}
	u, err := url.Parse(task.SourceURL)
	if err != nil || u.Scheme != "https" || u.Host != "kompege.ru" || u.User != nil || u.RawQuery != "" || !kompegeTaskPath.MatchString(u.Path) {
		return key, "", false
	}
	if (task.TaskNumber == 19 && u.Fragment != "") || (task.TaskNumber == 20 && u.Fragment != "20") || (task.TaskNumber == 21 && u.Fragment != "21") {
		return key, "", false
	}
	u.Fragment = ""
	key.id = u.String()
	if task.TaskNumber == 19 {
		common = task.ContentText
	}
	return key, common, true
}

func (db *DB) TaskRelatedBlocks(ctx context.Context, tasks []*Task) (map[int64]RelatedTaskBlock, error) {
	keys := make(map[taskBlockKey]bool)
	urls, ids := []string{}, []string{}
	for _, task := range tasks {
		if key, _, ok := taskBlock(task); ok && !keys[key] {
			keys[key] = true
			ids = append(ids, key.id)
			if key.site == "kompege.ru" {
				urls = append(urls, key.id, key.id+"#20", key.id+"#21")
			}
		}
	}
	result := make(map[int64]RelatedTaskBlock)
	if len(keys) == 0 {
		return result, nil
	}
	rows, err := db.Pool.Query(ctx, `SELECT `+selectTaskColumns+` FROM tasks t
	 JOIN task_versions v ON v.id=t.current_version_id
	 WHERE t.source_url=ANY($1::text[]) OR t.metadata->>'related_block_id'=ANY($2::text[])`, urls, ids)
	if err != nil {
		return nil, err
	}
	candidates, err := rowsToTasks(rows)
	rows.Close()
	if err != nil {
		return nil, err
	}
	return verifiedBlocks(tasks, candidates), nil
}

func verifiedBlocks(tasks, candidates []*Task) map[int64]RelatedTaskBlock {
	result := make(map[int64]RelatedTaskBlock)
	blocks := make(map[taskBlockKey]RelatedTaskBlock)
	invalid := make(map[taskBlockKey]bool)
	for _, task := range candidates {
		key, common, ok := taskBlock(task)
		if !ok {
			continue
		}
		block := blocks[key]
		if common != "" {
			if block.CommonText != "" && block.CommonText != common {
				invalid[key] = true
			}
			block.CommonText = common
		}
		for _, existing := range block.Tasks {
			if existing.TaskNumber == task.TaskNumber {
				invalid[key] = true
			}
		}
		block.Tasks = append(block.Tasks, RelatedTask{ID: task.ID, TaskNumber: task.TaskNumber, VersionID: task.CurrentVersionID, Content: task.ContentText})
		blocks[key] = block
	}
	for _, task := range tasks {
		key, _, ok := taskBlock(task)
		block := blocks[key]
		if !ok || invalid[key] || len(block.Tasks) < 2 || block.CommonText == "" {
			continue
		}
		sort.Slice(block.Tasks, func(i, j int) bool { return block.Tasks[i].TaskNumber < block.Tasks[j].TaskNumber })
		result[task.ID] = block
	}
	return result
}
