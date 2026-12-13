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

type KnowledgeVideo struct {
	ID          int64   `json:"id"`
	Title       string  `json:"title"`
	Description string  `json:"description"`
	URL         string  `json:"url"`
	TeacherName string  `json:"teacher_name"`
	Revision    int64   `json:"revision"`
	StudentIDs  []int64 `json:"student_ids,omitempty"`
}

type KnowledgeVideoInput struct {
	Title       string  `json:"title"`
	Description string  `json:"description"`
	URL         string  `json:"url"`
	Revision    int64   `json:"revision"`
	StudentIDs  []int64 `json:"student_ids"`
}

const knowledgeVideoFields = `v.id, v.title, v.description, v.video_url, teacher.name, v.revision`
const knowledgeActiveStudents = `ARRAY(
 SELECT grant_.student_id FROM knowledge_video_students grant_
 JOIN teacher_students relation ON relation.teacher_id=grant_.teacher_id AND relation.student_id=grant_.student_id
 JOIN users student ON student.id=grant_.student_id
 WHERE grant_.video_id=v.id AND relation.status='active' AND student.status='active'
 ORDER BY grant_.student_id)`

func scanKnowledgeVideo(row pgx.Row) (KnowledgeVideo, error) {
	var video KnowledgeVideo
	err := row.Scan(&video.ID, &video.Title, &video.Description, &video.URL, &video.TeacherName, &video.Revision, &video.StudentIDs)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrNotFound
	}
	return video, err
}

func (db *DB) ListKnowledgeVideos(ctx context.Context, userID, beforeID int64, limit int, teacher bool) ([]KnowledgeVideo, error) {
	query := `SELECT ` + knowledgeVideoFields + `, ` + knowledgeActiveStudents + `
	 FROM knowledge_videos v JOIN users teacher ON teacher.id=v.teacher_id
	 WHERE v.teacher_id=$1 AND ($2=0 OR v.id<$2) ORDER BY v.id DESC LIMIT $3`
	if !teacher {
		query = `SELECT ` + knowledgeVideoFields + `, ARRAY[]::bigint[]
		 FROM knowledge_video_students grant_ JOIN knowledge_videos v ON v.id=grant_.video_id
		 JOIN teacher_students relation ON relation.teacher_id=grant_.teacher_id AND relation.student_id=grant_.student_id
		 JOIN users teacher ON teacher.id=v.teacher_id
		 WHERE grant_.student_id=$1 AND relation.status='active' AND teacher.status='active'
		   AND ($2=0 OR v.id<$2) ORDER BY v.id DESC LIMIT $3`
	}
	rows, err := db.Pool.Query(ctx, query, userID, beforeID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	videos := make([]KnowledgeVideo, 0)
	for rows.Next() {
		video, err := scanKnowledgeVideo(rows)
		if err != nil {
			return nil, err
		}
		videos = append(videos, video)
	}
	return videos, rows.Err()
}

func (db *DB) GetKnowledgeVideo(ctx context.Context, teacherID, id int64) (KnowledgeVideo, error) {
	return scanKnowledgeVideo(db.Pool.QueryRow(ctx, `SELECT `+knowledgeVideoFields+`, `+knowledgeActiveStudents+`
	 FROM knowledge_videos v JOIN users teacher ON teacher.id=v.teacher_id
	 WHERE v.id=$1 AND v.teacher_id=$2`, id, teacherID))
}

func (db *DB) SaveKnowledgeVideo(ctx context.Context, teacherID, id int64, input KnowledgeVideoInput) (int64, error) {
	input.Title = strings.TrimSpace(input.Title)
	input.Description = strings.TrimSpace(input.Description)
	input.URL = strings.TrimSpace(input.URL)
	videoURL, err := url.Parse(input.URL)
	if input.Title == "" || utf8.RuneCountInString(input.Title) > 150 || utf8.RuneCountInString(input.Description) > 2000 ||
		strings.ContainsRune(input.Title, 0) || strings.ContainsRune(input.Description, 0) || len(input.URL) > 2048 ||
		strings.ContainsAny(input.URL, "\\") || strings.ContainsFunc(input.URL, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) ||
		err != nil || videoURL.Scheme != "https" || videoURL.Hostname() == "" || videoURL.User != nil ||
		(id == 0 && input.Revision != 0) || (id != 0 && input.Revision < 1) || len(input.StudentIDs) > 1000 {
		return 0, ErrValidation
	}

	tx, err := db.Pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	if id == 0 {
		err = tx.QueryRow(ctx, `INSERT INTO knowledge_videos (teacher_id,title,description,video_url)
		 VALUES ($1,$2,$3,$4) RETURNING id`, teacherID, input.Title, input.Description, videoURL.String()).Scan(&id)
	} else {
		var currentRevision int64
		err = tx.QueryRow(ctx, `SELECT revision FROM knowledge_videos WHERE id=$1 AND teacher_id=$2 FOR UPDATE`, id, teacherID).Scan(&currentRevision)
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, ErrNotFound
		}
		if err != nil {
			return 0, err
		}
		if currentRevision != input.Revision {
			return 0, ErrRevisionConflict
		}
		_, err = tx.Exec(ctx, `UPDATE knowledge_videos SET title=$2,description=$3,video_url=$4,revision=revision+1
		 WHERE id=$1`, id, input.Title, input.Description, videoURL.String())
	}
	if err != nil {
		return 0, err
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
