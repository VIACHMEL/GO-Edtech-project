package db

import (
	"context"
	"encoding/json"
	"time"
)

const (
	DefaultResultHistoryLimit = 30
	MaxResultHistoryLimit     = 100
)

type ResultSummaryOptions struct {
	// From and To are inclusive calendar dates in the requested zone.
	Zone      string
	From      *time.Time
	To        *time.Time
	StudentID *int64
	Before    *time.Time
	BeforeID  int64
	Limit     int
}

type ResultMetrics struct {
	Count   int64  `json:"count"`
	Score   string `json:"score"`
	Maximum string `json:"maximum"`
	Percent *int   `json:"percent"`
}

type StudentResultMetrics struct {
	StudentID   int64  `json:"student_id"`
	StudentName string `json:"student_name"`
	ResultMetrics
}

type TaskNumberResultMetrics struct {
	Subject    string `json:"subject"`
	ExamType   string `json:"exam_type"`
	TaskNumber *int   `json:"task_number"`
	Correct    int    `json:"correct"`
	Partial    int    `json:"partial"`
	Incorrect  int    `json:"incorrect"`
	ResultMetrics
}

type ResultHistoryEntry struct {
	ID          int64     `json:"id"`
	StudentID   int64     `json:"student_id"`
	StudentName string    `json:"student_name"`
	Title       string    `json:"title"`
	AttemptNo   int       `json:"attempt_no"`
	SubmittedAt time.Time `json:"submitted_at"`
	IsLate      bool      `json:"is_late"`
	Score       string    `json:"score"`
	Maximum     string    `json:"maximum"`
	Percent     *int      `json:"percent"`
}

type ResultSummary struct {
	Summary       ResultMetrics             `json:"summary"`
	ByStudent     []StudentResultMetrics    `json:"by_student"`
	ByTaskNumber  []TaskNumberResultMetrics `json:"by_task_number"`
	History       []ResultHistoryEntry      `json:"history"`
	Recent        []ResultHistoryEntry      `json:"recent"`
	NextCursor    string                    `json:"next_cursor"`
	Daily         []ResultDay               `json:"daily"`
	Weekly        []ResultWeek              `json:"weekly"`
	Activity      []ResultActivityDay       `json:"activity"`
	Solved        int                       `json:"solved"`
	Correct       int                       `json:"correct"`
	Timed         int                       `json:"timed"`
	OnTime        int                       `json:"on_time"`
	TimingUnknown int                       `json:"timing_unknown"`
}

type ResultDay struct {
	Day     string `json:"day"`
	Subject string `json:"subject"`
	Percent int    `json:"percent"`
}

type ResultWeek struct {
	Week   string `json:"week"`
	OnTime int    `json:"on_time"`
	Late   int    `json:"late"`
}

type ResultActivityDay struct {
	Day   string `json:"day"`
	Count int    `json:"count"`
}

// GetResultSummary uses one statement so access, aggregates, and history agree
// on the set of published results even if another result is published concurrently.
func (db *DB) GetResultSummary(ctx context.Context, actor int64, role string, options ResultSummaryOptions) (ResultSummary, error) {
	if actor <= 0 || (role != "teacher" && role != "student") ||
		(options.StudentID != nil && (role != "teacher" || *options.StudentID <= 0)) ||
		options.Limit < 1 || options.Limit > MaxResultHistoryLimit {
		return ResultSummary{}, ErrValidation
	}

	if options.Zone == "" {
		options.Zone = "Europe/Moscow"
	}
	const query = `
WITH actor AS (
	SELECT id, role, name
	FROM users
	WHERE id = $1 AND role = $2 AND status = 'active'
), linked AS (
	SELECT u.id, u.name
	FROM actor
	JOIN teacher_students ts ON ts.teacher_id = actor.id AND ts.status = 'active'
	JOIN users u ON u.id = ts.student_id AND u.role = 'student' AND u.status = 'active'
	WHERE actor.role = 'teacher' AND ($3::bigint IS NULL OR u.id = $3)
), scoped_assignments AS (
	SELECT a.id, a.student_id, actor.name AS student_name
	FROM actor
	JOIN assignments a ON a.student_id = actor.id
	WHERE actor.role = 'student' AND a.lesson_id IS NULL
	UNION ALL
	SELECT a.id, a.student_id, linked.name
	FROM linked
	JOIN assignments a ON a.student_id = linked.id AND a.assigned_by = $1 AND a.lesson_id IS NULL
), eligible AS (
	SELECT at.id, sa.student_id, sa.student_name, w.title, w.subject, at.attempt_no, at.submitted_at, at.is_late, at.had_deadline
	FROM scoped_assignments sa
	JOIN attempts at ON at.assignment_id = sa.id
	JOIN worksheets w ON w.id = at.worksheet_id
	WHERE at.status = 'reviewed' AND at.result_published_at IS NOT NULL
	  AND ($4::date IS NULL OR at.submitted_at >= ($4::date::timestamp AT TIME ZONE $9::text))
	  AND ($5::date IS NULL OR at.submitted_at < (($5::date + 1)::timestamp AT TIME ZONE $9::text))
), positions AS (
	SELECT p.id AS attempt_id, aa.score, aa.is_correct, wi.max_score AS maximum,
		(COALESCE(aa.answer_text, '') <> '' OR (aa.answer_data IS NOT NULL AND aa.answer_data <> 'null'::jsonb)) AS answered,
		COALESCE(NULLIF(t.subject, ''), p.subject) AS subject, COALESCE(t.exam_type, '') AS exam_type,
		CASE WHEN t.task_number > 0 THEN t.task_number END AS task_number
	FROM eligible p
	JOIN attempt_answers aa ON aa.attempt_id = p.id AND aa.score IS NOT NULL
	JOIN worksheet_items wi ON wi.id = aa.worksheet_item_id
	LEFT JOIN task_versions tv ON tv.id = wi.task_version_id
	LEFT JOIN tasks t ON t.id = tv.task_id
), attempt_scores AS (
	SELECT attempt_id, SUM(score) AS score, SUM(maximum) AS maximum
	FROM positions
	GROUP BY attempt_id
), attempt_metrics AS (
	SELECT p.id, p.student_id, p.student_name, p.title, p.subject, p.attempt_no, p.submitted_at, p.is_late,
		COALESCE(a.score, 0.00) AS score, COALESCE(a.maximum, 0.00) AS maximum
	FROM eligible p
	LEFT JOIN attempt_scores a ON a.attempt_id = p.id
), rollups AS (
	SELECT student_id, student_name, COUNT(*) AS count,
		COALESCE(SUM(score), 0.00) AS score, COALESCE(SUM(maximum), 0.00) AS maximum
	FROM attempt_metrics
	GROUP BY GROUPING SETS ((), (student_id, student_name))
), task_rollups AS (
	SELECT subject, exam_type, task_number, COUNT(*) AS count, SUM(score) AS score, SUM(maximum) AS maximum,
		COUNT(*) FILTER (WHERE score = maximum) AS correct,
		COUNT(*) FILTER (WHERE score > 0 AND score < maximum) AS partial,
		COUNT(*) FILTER (WHERE score = 0 AND maximum > 0) AS incorrect
	FROM positions
	GROUP BY subject, exam_type, task_number
), history AS (
	SELECT id, student_id, student_name, title, attempt_no, submitted_at, is_late, score::text AS score,
		maximum::text AS maximum, ROUND(100 * score / NULLIF(maximum, 0))::int AS percent
	FROM attempt_metrics
	WHERE $6::timestamptz IS NULL OR (submitted_at, id) < ($6, $7::bigint)
	ORDER BY submitted_at DESC, id DESC
	LIMIT $8
), recent AS (
	SELECT id, student_id, student_name, title, attempt_no, submitted_at, is_late, score::text AS score,
		maximum::text AS maximum, ROUND(100 * score / maximum)::int AS percent
	FROM attempt_metrics
	WHERE maximum > 0 AND ($2 = 'student' OR $3 IS NOT NULL)
	ORDER BY submitted_at DESC, id DESC
	LIMIT 10
), by_student AS (
	SELECT student_id, student_name, count, score::text AS score, maximum::text AS maximum,
		ROUND(100 * score / NULLIF(maximum, 0))::int AS percent
	FROM rollups
	WHERE student_id IS NOT NULL AND $2 = 'teacher'
), by_task_number AS (
	SELECT subject, exam_type, task_number, count, correct, partial, incorrect, score::text AS score, maximum::text AS maximum,
		ROUND(100 * score / NULLIF(maximum, 0))::int AS percent
	FROM task_rollups
), overall AS (
	SELECT count, score::text AS score, maximum::text AS maximum,
		ROUND(100 * score / NULLIF(maximum, 0))::int AS percent
	FROM rollups
	WHERE student_id IS NULL
), plotted_days AS (
	SELECT DISTINCT (submitted_at AT TIME ZONE $9::text)::date AS day
	FROM attempt_metrics WHERE maximum > 0 ORDER BY day DESC LIMIT 30
), daily AS (
	SELECT d.day, a.subject, ROUND(100 * SUM(a.score) / SUM(a.maximum))::int AS percent
	FROM attempt_metrics a JOIN plotted_days d ON d.day=(a.submitted_at AT TIME ZONE $9::text)::date
	WHERE a.maximum > 0 GROUP BY d.day, a.subject
), weekly AS (
	SELECT date_trunc('week', submitted_at AT TIME ZONE $9::text)::date AS week,
		COUNT(*) FILTER (WHERE NOT is_late) AS on_time, COUNT(*) FILTER (WHERE is_late) AS late
	FROM eligible WHERE had_deadline IS TRUE GROUP BY 1 ORDER BY week DESC LIMIT 8
), activity AS (
	SELECT (e.submitted_at AT TIME ZONE $9::text)::date AS day, COUNT(*) AS count
	FROM eligible e JOIN positions p ON p.attempt_id = e.id AND p.answered
	GROUP BY 1 ORDER BY day DESC LIMIT 93
)
SELECT jsonb_build_object(
	'summary', (SELECT to_jsonb(overall) FROM overall),
	'by_student', COALESCE((SELECT jsonb_agg(by_student ORDER BY student_name, student_id) FROM by_student), '[]'),
	'by_task_number', COALESCE((SELECT jsonb_agg(by_task_number ORDER BY subject, exam_type, task_number NULLS LAST) FROM by_task_number), '[]'),
	'history', COALESCE((SELECT jsonb_agg(history ORDER BY submitted_at DESC, id DESC) FROM history), '[]'),
	'recent', COALESCE((SELECT jsonb_agg(recent ORDER BY submitted_at, id) FROM recent), '[]'),
	'daily', COALESCE((SELECT jsonb_agg(daily ORDER BY day, subject) FROM daily), '[]'),
	'weekly', COALESCE((SELECT jsonb_agg(weekly ORDER BY week) FROM weekly), '[]'),
	'activity', COALESCE((SELECT jsonb_agg(activity ORDER BY day) FROM activity), '[]'),
	'solved', (SELECT COUNT(*) FROM positions WHERE answered),
	'correct', (SELECT COUNT(*) FROM positions WHERE is_correct),
	'timed', (SELECT COUNT(*) FROM eligible WHERE had_deadline IS TRUE),
	'on_time', (SELECT COUNT(*) FROM eligible WHERE had_deadline IS TRUE AND NOT is_late),
 'timing_unknown', (SELECT COUNT(*) FROM eligible WHERE had_deadline IS NULL)
)
FROM actor
WHERE $3 IS NULL OR EXISTS (SELECT 1 FROM linked)`

	var result ResultSummary
	err := db.Pool.QueryRow(ctx, query, actor, role, options.StudentID, options.From, options.To,
		options.Before, options.BeforeID, options.Limit+1, options.Zone).Scan(&result)
	return result, worksheetError(err)
}

// PublishedComments pages over attempts with feedback, never over assignments.
func (db *DB) PublishedComments(ctx context.Context, studentID int64, options ResultSummaryOptions) ([]json.RawMessage, error) {
	rows, err := db.Pool.Query(ctx, `WITH feedback AS (
 SELECT at.id,at.submitted_at,at.attempt_no,w.title,
 json_agg(json_build_object('item_id',wi.id,'position',wi.position,'text',aa.teacher_comment) ORDER BY wi.position) AS comments
 FROM assignments a JOIN attempts at ON at.assignment_id=a.id JOIN worksheets w ON w.id=at.worksheet_id
 JOIN attempt_answers aa ON aa.attempt_id=at.id JOIN worksheet_items wi ON wi.id=aa.worksheet_item_id
 WHERE a.student_id=$1 AND a.lesson_id IS NULL AND at.status='reviewed' AND at.result_published_at IS NOT NULL
 AND aa.score IS NOT NULL AND aa.teacher_comment ~ '[^[:space:]]'
 AND ($2::date IS NULL OR at.submitted_at>=($2::date::timestamp AT TIME ZONE $4::text))
 AND ($3::date IS NULL OR at.submitted_at<(($3::date+1)::timestamp AT TIME ZONE $4::text))
 GROUP BY at.id,w.title)
 SELECT row_to_json(f) FROM feedback f WHERE $5::bigint=0 OR (f.submitted_at,f.id)<
 (SELECT submitted_at,id FROM feedback WHERE id=$5)
 ORDER BY submitted_at DESC,id DESC LIMIT 31`, studentID, options.From, options.To, options.Zone, options.BeforeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []json.RawMessage{}
	for rows.Next() {
		var row json.RawMessage
		if err := rows.Scan(&row); err != nil {
			return nil, err
		}
		result = append(result, row)
	}
	return result, rows.Err()
}
