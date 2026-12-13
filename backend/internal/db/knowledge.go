package db

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

const KnowledgeFileLimit = 10 * 1024 * 1024

type KnowledgeMaterial struct {
	ID          int64   `json:"id"`
	Title       string  `json:"title"`
	Description string  `json:"description"`
	URL         string  `json:"url"`
	TeacherName string  `json:"teacher_name"`
	Revision    int64   `json:"revision"`
	StudentIDs  []int64 `json:"student_ids,omitempty"`
	ExamType    string  `json:"exam_type,omitempty"`
	Subject     string  `json:"subject,omitempty"`
	TaskNumber  int     `json:"task_number,omitempty"`
	FileName    string  `json:"file_name,omitempty"`
}

type KnowledgeMaterialInput struct {
	Title       string  `json:"title"`
	Description string  `json:"description"`
	URL         string  `json:"url"`
	Revision    int64   `json:"revision"`
	StudentIDs  []int64 `json:"student_ids"`
	ExamType    string  `json:"exam_type"`
	Subject     string  `json:"subject"`
	TaskNumber  int     `json:"task_number"`
}

type KnowledgeDocument struct {
	Name, MIME        string
	Original, Preview []byte
}

const knowledgeFields = `v.id, v.title, v.description, COALESCE(v.video_url, ''), teacher.name, v.revision,
 v.exam_type, v.subject, v.task_number, COALESCE(file.filename, '')`
const knowledgeJoins = ` FROM knowledge_videos v JOIN users teacher ON teacher.id=v.teacher_id
 LEFT JOIN knowledge_material_files file ON file.material_id=v.id`
const knowledgeStudentAccess = `teacher.status='active' AND EXISTS (
 SELECT 1 FROM knowledge_video_students recipient JOIN teacher_students relation
 ON relation.teacher_id=recipient.teacher_id AND relation.student_id=recipient.student_id
 WHERE recipient.video_id=v.id AND recipient.student_id=$1 AND relation.status='active')`
const knowledgeActiveStudents = `ARRAY(
 SELECT grant_.student_id FROM knowledge_video_students grant_
 JOIN teacher_students relation ON relation.teacher_id=grant_.teacher_id AND relation.student_id=grant_.student_id
 JOIN users student ON student.id=grant_.student_id
 WHERE grant_.video_id=v.id AND relation.status='active' AND student.status='active'
 ORDER BY grant_.student_id)`

func scanKnowledgeMaterial(row pgx.Row) (KnowledgeMaterial, error) {
	var item KnowledgeMaterial
	err := row.Scan(&item.ID, &item.Title, &item.Description, &item.URL, &item.TeacherName, &item.Revision,
		&item.ExamType, &item.Subject, &item.TaskNumber, &item.FileName, &item.StudentIDs)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrNotFound
	}
	return item, err
}

func (db *DB) ListKnowledgeMaterials(ctx context.Context, userID, beforeID int64, limit int, teacher, onlyVideos bool) ([]KnowledgeMaterial, error) {
	access, audience := "v.teacher_id=$1", knowledgeActiveStudents
	if !teacher {
		access, audience = knowledgeStudentAccess, "ARRAY[]::bigint[]"
	}
	query := `SELECT ` + knowledgeFields + `, ` + audience + knowledgeJoins + ` WHERE ` + access +
		` AND ($2=0 OR v.id<$2) AND (NOT $4 OR v.video_url IS NOT NULL) ORDER BY v.id DESC LIMIT $3`
	rows, err := db.Pool.Query(ctx, query, userID, beforeID, limit, onlyVideos)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]KnowledgeMaterial, 0)
	for rows.Next() {
		item, err := scanKnowledgeMaterial(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (db *DB) GetKnowledgeMaterial(ctx context.Context, teacherID, id int64, onlyVideos bool) (KnowledgeMaterial, error) {
	return scanKnowledgeMaterial(db.Pool.QueryRow(ctx, `SELECT `+knowledgeFields+`, `+knowledgeActiveStudents+knowledgeJoins+
		` WHERE v.id=$1 AND v.teacher_id=$2 AND (NOT $3 OR v.video_url IS NOT NULL)`, id, teacherID, onlyVideos))
}

func (db *DB) ReadKnowledgeFile(ctx context.Context, userID, id int64, teacher, preview bool) (string, string, []byte, error) {
	access := knowledgeStudentAccess
	if teacher {
		access = "v.teacher_id=$1"
	}
	var name, mime string
	var data []byte
	err := db.Pool.QueryRow(ctx, `SELECT file.filename, file.mime, CASE WHEN $3 THEN file.preview ELSE file.original END
	 FROM knowledge_material_files file JOIN knowledge_videos v ON v.id=file.material_id
	 JOIN users teacher ON teacher.id=v.teacher_id WHERE v.id=$2 AND `+access, userID, id, preview).Scan(&name, &mime, &data)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrNotFound
	}
	return name, mime, data, err
}

func (input KnowledgeMaterialInput) validTopic() bool {
	if input.ExamType == "" && input.Subject == "" {
		return input.TaskNumber == 0
	}
	limits := map[string]int{"ege:informatics": 27, "oge:informatics": 16, "ege:math": 19, "oge:math": 25}
	limit := limits[input.ExamType+":"+input.Subject]
	return limit > 0 && input.TaskNumber >= 0 && input.TaskNumber <= limit
}

func (db *DB) SaveKnowledgeMaterial(ctx context.Context, teacherID, id int64, input KnowledgeMaterialInput, file *KnowledgeDocument, onlyVideos bool) (int64, error) {
	input.Title = strings.TrimSpace(input.Title)
	input.Description = strings.TrimSpace(input.Description)
	input.URL = strings.TrimSpace(input.URL)
	if input.Title == "" || utf8.RuneCountInString(input.Title) > 150 || utf8.RuneCountInString(input.Description) > 2000 ||
		strings.ContainsRune(input.Title, 0) || strings.ContainsRune(input.Description, 0) || len(input.URL) > 2048 ||
		strings.ContainsAny(input.URL, "\\") || strings.ContainsFunc(input.URL, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) ||
		(id == 0 && input.Revision != 0) || (id != 0 && input.Revision < 1) || len(input.StudentIDs) > 1000 || !input.validTopic() {
		return 0, ErrValidation
	}
	var videoURL *string
	if input.URL != "" {
		parsed, err := url.Parse(input.URL)
		if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" || parsed.User != nil || file != nil {
			return 0, ErrValidation
		}
		normalized := parsed.String()
		if len(normalized) > 2048 {
			return 0, ErrValidation
		}
		videoURL = &normalized
	}
	if (id == 0 && file == nil && videoURL == nil) || (file != nil && (id != 0 || onlyVideos)) {
		return 0, ErrValidation
	}

	tx, err := db.Pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	if id == 0 {
		err = tx.QueryRow(ctx, `INSERT INTO knowledge_videos (teacher_id,title,description,video_url,exam_type,subject,task_number)
		 VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id`, teacherID, input.Title, input.Description, videoURL,
			input.ExamType, input.Subject, input.TaskNumber).Scan(&id)
	} else {
		var currentRevision int64
		var isVideo bool
		err = tx.QueryRow(ctx, `SELECT revision,video_url IS NOT NULL FROM knowledge_videos
		 WHERE id=$1 AND teacher_id=$2 AND (NOT $3 OR video_url IS NOT NULL) FOR UPDATE`, id, teacherID, onlyVideos).
			Scan(&currentRevision, &isVideo)
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, ErrNotFound
		}
		if err != nil {
			return 0, err
		}
		if currentRevision != input.Revision {
			return 0, ErrRevisionConflict
		}
		if isVideo != (videoURL != nil) {
			return 0, ErrValidation
		}
		_, err = tx.Exec(ctx, `UPDATE knowledge_videos SET title=$2,description=$3,video_url=$4,revision=revision+1,
		 exam_type=CASE WHEN $8 THEN exam_type ELSE $5 END,
		 subject=CASE WHEN $8 THEN subject ELSE $6 END,
		 task_number=CASE WHEN $8 THEN task_number ELSE $7 END
		 WHERE id=$1`, id, input.Title, input.Description, videoURL,
			input.ExamType, input.Subject, input.TaskNumber, onlyVideos)
	}
	if err != nil {
		return 0, err
	}
	if file != nil {
		_, err := tx.Exec(ctx, `INSERT INTO knowledge_material_files (material_id,filename,mime,original,preview)
		 VALUES ($1,$2,$3,$4,$5)`, id, file.Name, file.MIME, file.Original, file.Preview)
		if err != nil {
			return 0, err
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM knowledge_video_students WHERE video_id=$1`, id); err != nil {
		return 0, err
	}
	if len(input.StudentIDs) != 0 {
		// Lock active relationships while granting access. Any invalid or duplicate recipient rolls back the edit.
		grants, err := tx.Exec(ctx, `INSERT INTO knowledge_video_students (video_id, teacher_id, student_id)
		 SELECT $1, relation.teacher_id, relation.student_id FROM teacher_students relation
		 JOIN users student ON student.id=relation.student_id AND student.role='student' AND student.status='active'
		 WHERE relation.teacher_id=$2 AND relation.student_id=ANY($3) AND relation.status='active'
		 FOR SHARE OF relation, student`, id, teacherID, input.StudentIDs)
		if err != nil {
			return 0, err
		}
		if grants.RowsAffected() != int64(len(input.StudentIDs)) {
			return 0, ErrValidation
		}
	}
	return id, tx.Commit(ctx)
}
