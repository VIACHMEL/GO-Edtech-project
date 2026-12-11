package db

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type HomeworkProgress struct {
	Saved int `json:"saved"`
	Total int `json:"total"`
}

type HomeworkRow struct {
	ID            int64             `json:"id"`
	WorksheetID   int64             `json:"worksheet_id"`
	StudentID     int64             `json:"student_id"`
	Title         string            `json:"worksheet_title"`
	StudentName   string            `json:"student_name"`
	Subject       string            `json:"subject"`
	Distribution  string            `json:"distribution_id"`
	DueAt         *time.Time        `json:"due_at"`
	Status        string            `json:"status"`
	AttemptStatus string            `json:"attempt_status,omitempty"`
	AttemptID     int64             `json:"attempt_id,omitempty"`
	LessonID      *int64            `json:"lesson_id,omitempty"`
	AttemptNo     int               `json:"attempt_no,omitempty"`
	PublishedAt   *time.Time        `json:"result_published_at,omitempty"`
	Score         *float64          `json:"score,omitempty"`
	MaxScore      *float64          `json:"max_score,omitempty"`
	SubmittedAt   *time.Time        `json:"submitted_at,omitempty"`
	CanRemind     bool              `json:"can_remind"`
	Progress      *HomeworkProgress `json:"progress"`
}

type HomeworkFilter struct {
	Query        string
	Sort         string
	StudentID    int64
	BeforeID     int64
	Limit        int
	Tab          string
	Distribution string
}

type HomeworkPage struct {
	Total        int           `json:"total"`
	NextBeforeID *int64        `json:"next_before_id"`
	Rows         []HomeworkRow `json:"rows"`
}

func (db *DB) ListTeacherHomework(ctx context.Context, teacher, student, before int64, limit int, activeOnly bool) (HomeworkPage, error) {
	tab := "deliveries"
	if activeOnly {
		tab = "active"
	}
	return db.TeacherHomeworkPage(ctx, teacher, HomeworkFilter{StudentID: student, BeforeID: before, Limit: limit, Tab: tab})
}

func (db *DB) TeacherHomeworkPage(ctx context.Context, teacher int64, filter HomeworkFilter) (HomeworkPage, error) {
	var page HomeworkPage
	student, before, limit, tab := filter.StudentID, filter.BeforeID, filter.Limit, filter.Tab
	if !validDeadlineSort(filter.Sort) && !((tab == "review" || tab == "reviewed") && (filter.Sort == "oldest" || filter.Sort == "newest")) {
		return page, ErrValidation
	}
	switch tab {
	case "deliveries", "active", "completed", "review", "reviewed", "lesson":
	default:
		return page, ErrValidation
	}
	if filter.Distribution != "" {
		var id pgtype.UUID
		if id.Scan(filter.Distribution) != nil || !id.Valid || tab != "deliveries" || student != 0 || before != 0 {
			return page, ErrValidation
		}
	}
	if len([]rune(filter.Query)) > 160 || student < 0 || before < 0 || limit < 1 || limit > 100 {
		return page, ErrValidation
	}
	err := db.learningTx(ctx, teacher, "teacher", func(tx pgx.Tx) error {
		if student != 0 {
			var linked bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM teacher_students
				WHERE teacher_id=$1 AND student_id=$2 AND status='active')`, teacher, student).Scan(&linked); err != nil {
				return err
			}
			if !linked {
				return ErrNotFound
			}
		}
		// Filters select deliveries before paging them. The key includes recipients
		// whose links were removed, so dropping visibility cannot move a delivery.
		return tx.QueryRow(ctx, `
			WITH visible AS (
				SELECT a.id, a.student_id, u.name AS student_name, a.worksheet_id, a.distribution_id, a.due_at, a.status, a.lesson_id,
                    (strpos(lower(w0.title),lower($8::text))>0 OR strpos(lower(u.name),lower($8))>0) AS matches_search,
					latest.id AS attempt_id, latest.status AS attempt_status, latest.submitted_at, latest.attempt_no, latest.result_published_at,
					(u.status='active' AND u.telegram_id IS NOT NULL AND u.telegram_reminders
						AND a.status='active' AND (a.due_at IS NULL OR a.due_at>=now())
						AND coalesce(latest.status,'draft')='draft') AS can_remind
				FROM assignments a JOIN teacher_students ts
					ON ts.teacher_id=a.assigned_by AND ts.student_id=a.student_id AND ts.status='active'
				JOIN worksheets w0 ON w0.id=a.worksheet_id
                JOIN users u ON u.id=a.student_id
				LEFT JOIN LATERAL (
					SELECT id, status, submitted_at, attempt_no, result_published_at FROM attempts WHERE assignment_id=a.id ORDER BY attempt_no DESC LIMIT 1
				) latest ON true
				WHERE a.assigned_by=$1 AND ((a.lesson_id IS NULL AND $5<>'lesson') OR
                    ($5='lesson' AND u.status='active' AND EXISTS (SELECT 1 FROM lessons l JOIN lesson_participants lp ON lp.lesson_id=l.id
                       WHERE l.id=a.lesson_id AND l.teacher_id=$1 AND l.started_at IS NOT NULL AND lp.student_id=a.student_id))) AND ($6::text='' OR a.distribution_id=NULLIF($6,'')::uuid)
			), matching_distributions AS (
				SELECT DISTINCT distribution_id FROM visible
				WHERE matches_search AND $5::text='deliveries' AND ($2::bigint=0 OR student_id=$2)
			), buckets AS (
				SELECT max(a.id) AS key, a.distribution_id, min(a.due_at) AS deadline, NULL::timestamptz AS activity
				FROM assignments a JOIN matching_distributions d ON d.distribution_id=a.distribution_id
				WHERE a.assigned_by=$1 GROUP BY a.distribution_id
				UNION ALL
				SELECT id, distribution_id, due_at AS deadline, CASE WHEN $5='reviewed' THEN result_published_at ELSE submitted_at END FROM visible
				WHERE matches_search AND ($2=0 OR student_id=$2) AND CASE $5
					WHEN 'active' THEN status='active'
						AND coalesce(attempt_status,'draft')='draft'
					WHEN 'lesson' THEN attempt_id IS NOT NULL
					WHEN 'completed' THEN status<>'active' OR attempt_status IN ('submitted','reviewed')
					WHEN 'review' THEN attempt_status='submitted'
					WHEN 'reviewed' THEN attempt_status='reviewed'
					ELSE false END
			), ranked AS (
                SELECT key, distribution_id, row_number() OVER (ORDER BY
                    CASE WHEN $7::text='oldest' THEN activity END ASC NULLS LAST,
                    CASE WHEN $7='newest' THEN activity END DESC NULLS LAST,
                    CASE WHEN $7='deadline' THEN deadline END ASC NULLS LAST,
                    CASE WHEN $7='deadline_desc' THEN deadline END DESC NULLS LAST,
                    key DESC) AS position FROM buckets
            ), candidates AS (
                SELECT key,distribution_id,position FROM ranked
                WHERE $3::bigint=0 OR ($7='' AND key<$3) OR ($7<>'' AND position>(SELECT position FROM ranked WHERE key=$3))
                ORDER BY position LIMIT ($4::int+1)
            ), selected AS (
                SELECT key,distribution_id,position FROM candidates ORDER BY position LIMIT $4
			), details AS (
				SELECT selected.key,selected.position,a.id, a.student_id, a.student_name, a.worksheet_id, a.distribution_id, a.can_remind,
					w.title AS worksheet_title, w.subject, a.status, a.due_at,
					a.attempt_status, a.attempt_id, a.submitted_at, a.lesson_id, a.attempt_no, a.result_published_at,
                    CASE WHEN a.result_published_at IS NOT NULL THEN progress.score END AS score,
                    CASE WHEN a.result_published_at IS NOT NULL THEN progress.maximum END AS max_score,
					CASE WHEN a.attempt_id IS NOT NULL THEN jsonb_build_object('saved', progress.saved, 'total', progress.total) END AS progress
				FROM selected JOIN visible a ON a.distribution_id=selected.distribution_id AND ($5='deliveries' OR a.id=selected.key)
				JOIN worksheets w ON w.id=a.worksheet_id
				LEFT JOIN LATERAL (
					SELECT count(*) AS total, sum(ans.score) AS score, sum(wi.max_score) AS maximum,
						count(*) FILTER (WHERE coalesce(answer_text, '')<>'' OR (answer_data IS NOT NULL AND answer_data<>'null'::jsonb)) AS saved
					FROM attempt_answers ans JOIN worksheet_items wi ON wi.id=ans.worksheet_item_id WHERE ans.attempt_id=a.attempt_id
				) progress ON a.attempt_id IS NOT NULL
			)
			SELECT (SELECT count(*) FROM buckets),
				CASE WHEN (SELECT count(*) FROM candidates)>$4 THEN (SELECT key FROM selected ORDER BY position DESC LIMIT 1) END,
				coalesce((SELECT jsonb_agg(to_jsonb(details)-'key'-'position' ORDER BY position,id DESC) FROM details), '[]'::jsonb)
		`, teacher, student, before, limit, tab, filter.Distribution, filter.Sort, filter.Query).Scan(&page.Total, &page.NextBeforeID, &page.Rows)
	})
	if err == nil && filter.Distribution != "" && page.Total == 0 {
		return page, ErrNotFound
	}
	return page, err
}
