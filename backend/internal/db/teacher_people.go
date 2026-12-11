package db

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

type StudentCardSettings struct {
	Phone         string     `json:"phone"`
	Telegram      string     `json:"telegram"`
	Program       string     `json:"program"`
	Note          string     `json:"note"`
	NoteUpdatedAt *time.Time `json:"note_updated_at,omitempty"`
	AvatarColor   string     `json:"avatar_color"`
	WeeklyMinutes *int       `json:"weekly_minutes,omitempty"`
	RateKopecks   *int64     `json:"rate_kopecks,omitempty"`
}

type StudentCardPatch struct {
	Phone       *string `json:"phone"`
	Telegram    *string `json:"telegram"`
	Program     *string `json:"program"`
	Note        *string `json:"note"`
	AvatarColor *string `json:"avatar_color"`
}

const activeStudentCard = `ts.teacher_id=$1 AND ts.student_id=$2 AND ts.status='active'
	AND EXISTS (SELECT 1 FROM users t WHERE t.id=ts.teacher_id AND t.role='teacher' AND t.status='active')
	AND EXISTS (SELECT 1 FROM users s WHERE s.id=ts.student_id AND s.role='student' AND s.status='active')`

func scanStudentCard(row pgx.Row) (StudentCardSettings, error) {
	var card StudentCardSettings
	err := row.Scan(&card.Phone, &card.Telegram, &card.Program, &card.Note, &card.AvatarColor, &card.NoteUpdatedAt)
	if err != nil {
		return StudentCardSettings{}, userDBError("student card", err)
	}
	return card, nil
}

func (db *DB) GetStudentCard(ctx context.Context, teacher, student int64) (StudentCardSettings, error) {
	var card StudentCardSettings
	err := db.Pool.QueryRow(ctx, `SELECT ts.phone,ts.telegram,ts.program,ts.note,ts.avatar_color,ts.note_updated_at,
		COALESCE(p.weekly_minutes,c.weekly_minutes),COALESCE(p.rate_kopecks,c.rate_minor)
		FROM teacher_students ts
		LEFT JOIN journal_student_profiles p ON p.teacher_id=ts.teacher_id AND p.student_id=ts.student_id
		LEFT JOIN crm_students c ON c.teacher_id=ts.teacher_id AND c.platform_student_id=ts.student_id
		WHERE `+activeStudentCard, teacher, student).Scan(
		&card.Phone, &card.Telegram, &card.Program, &card.Note, &card.AvatarColor, &card.NoteUpdatedAt, &card.WeeklyMinutes, &card.RateKopecks)
	if err != nil {
		return StudentCardSettings{}, userDBError("student card", err)
	}
	return card, nil
}

func (db *DB) UpdateStudentCard(ctx context.Context, teacher, student int64, patch StudentCardPatch) (StudentCardSettings, error) {
	if patch.Phone == nil && patch.Telegram == nil && patch.Program == nil && patch.Note == nil && patch.AvatarColor == nil {
		return StudentCardSettings{}, ErrValidation
	}
	return scanStudentCard(db.Pool.QueryRow(ctx, `UPDATE teacher_students ts SET
		phone=COALESCE(trim($3),phone),telegram=COALESCE(trim($4),telegram),program=COALESCE(trim($5),program),
		note_updated_at=CASE WHEN $6::text IS NOT NULL THEN now() ELSE note_updated_at END,
        note=COALESCE($6,note),avatar_color=COALESCE($7,avatar_color)
		WHERE `+activeStudentCard+` RETURNING phone,telegram,program,note,avatar_color,note_updated_at`,
		teacher, student, patch.Phone, patch.Telegram, patch.Program, patch.Note, patch.AvatarColor))
}

func (db *DB) CreateTeacherStudent(ctx context.Context, teacher int64, input NewUser, card StudentCardSettings) (*User, error) {
	if input.Role != "student" || utf8.RuneCountInString(strings.TrimSpace(input.Name)) > 160 {
		return nil, ErrValidation
	}
	tx, err := db.Pool.Begin(ctx)
	if err != nil {
		return nil, userDBError("begin create teacher student", err)
	}
	defer tx.Rollback(ctx)
	student, err := insertUser(ctx, tx, input)
	if err != nil {
		return nil, err
	}
	var id int64
	err = tx.QueryRow(ctx, `INSERT INTO teacher_students (teacher_id,student_id,phone,telegram,program,note,note_updated_at)
		SELECT t.id,$2,trim($3),trim($4),trim($5),$6,CASE WHEN $6<>'' THEN now() END FROM users t
		WHERE t.id=$1 AND t.role='teacher' AND t.status='active' FOR SHARE
		RETURNING student_id`, teacher, student.ID, card.Phone, card.Telegram, card.Program, card.Note).Scan(&id)
	if err != nil {
		return nil, userDBError("link new student", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, userDBError("commit create teacher student", err)
	}
	return student, nil
}

func validGroupExam(exam string) bool { return exam == "" || exam == "oge" || exam == "ege" }

// CreateGroupWithMembers stores the group and its initial roster together.
func (db *DB) CreateGroupWithMembers(ctx context.Context, input NewGroup, exam string, members []int64) (*Group, error) {
	if !validGroupExam(exam) || len(members) > 100 {
		return nil, ErrValidation
	}
	name, subject, err := validateGroupInput(input.Name, input.Subject)
	if err != nil {
		return nil, err
	}
	tx, err := db.Pool.Begin(ctx)
	if err != nil {
		return nil, userDBError("begin create group", err)
	}
	defer tx.Rollback(ctx)
	const query = `INSERT INTO groups (teacher_id,name,subject,exam)
		SELECT id,$2,$3,$4 FROM users WHERE id=$1 AND role='teacher' AND status='active' FOR SHARE
		RETURNING ` + groupColumns
	group, err := scanGroup(tx.QueryRow(ctx, query, input.TeacherID, name, subject, exam))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrValidation
	}
	if err != nil {
		return nil, userDBError("create group with members", err)
	}
	if len(members) > 0 {
		const add = `WITH requested AS (SELECT DISTINCT unnest($3::bigint[]) AS id),
			linked AS (
				SELECT ts.student_id FROM requested r JOIN teacher_students ts ON ts.teacher_id=$1 AND ts.student_id=r.id
				JOIN users s ON s.id=ts.student_id WHERE ts.status='active' AND s.role='student' AND s.status='active'
				ORDER BY ts.student_id FOR SHARE OF ts,s),
			added AS (INSERT INTO group_members (group_id,student_id) SELECT $2,student_id FROM linked RETURNING 1)
			SELECT (SELECT count(*) FROM added) = (SELECT count(*) FROM requested)`
		var complete bool
		if err := tx.QueryRow(ctx, add, input.TeacherID, group.ID, members).Scan(&complete); err != nil {
			return nil, userDBError("add initial group members", err)
		}
		if !complete {
			return nil, ErrValidation
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, userDBError("commit create group with members", err)
	}
	return group, nil
}

func (db *DB) UpdateGroupWithExam(ctx context.Context, groupID, teacherID int64, name string, subject *string, exam string) (*Group, error) {
	if !validGroupExam(exam) {
		return nil, ErrValidation
	}
	name, subject, err := validateGroupInput(name, subject)
	if err != nil {
		return nil, err
	}
	const query = `UPDATE groups SET name=$3,subject=$4,exam=$5
		WHERE id=$1 AND teacher_id=$2 AND status='active' RETURNING ` + groupColumns
	group, err := scanGroup(db.Pool.QueryRow(ctx, query, groupID, teacherID, name, subject, exam))
	if err != nil {
		return nil, userDBError("update group exam", err)
	}
	return group, nil
}

type StudentBoardCard struct {
	ID        int64           `json:"id"`
	AttemptID int64           `json:"attempt_id"`
	Title     string          `json:"title"`
	Position  *int            `json:"position"`
	UpdatedAt time.Time       `json:"updated_at"`
	Preview   json.RawMessage `json:"preview"`
}

func (db *DB) ListTeacherBoardCards(ctx context.Context, teacher int64, student, group *int64) ([]StudentBoardCard, error) {
	const query = `SELECT b.id,p.id,w.title,i.position,b.updated_at,
		COALESCE((SELECT jsonb_agg(jsonb_build_object('type',e->'type','x',e->'x','y',e->'y',
			'width',e->'width','height',e->'height','text',left(e->>'text',64),'angle',e->'angle',
			'points',jsonb_path_query_array(e->'points','$[0 to 23]')))
			FROM (SELECT e FROM jsonb_array_elements(b.snapshot) AS e
				WHERE e->>'type' IN ('rectangle','ellipse','diamond','text','line','arrow','freedraw')
				AND e->>'isDeleted' IS DISTINCT FROM 'true' LIMIT 36) preview),'[]'::jsonb)
		FROM boards b JOIN board_links l ON l.board_id=b.id
		JOIN attempts p ON p.id=l.attempt_id JOIN assignments a ON a.id=p.assignment_id
		JOIN worksheets w ON w.id=a.worksheet_id LEFT JOIN worksheet_items i ON i.id=l.worksheet_item_id
		JOIN teacher_students ts ON ts.teacher_id=a.assigned_by AND ts.student_id=a.student_id AND ts.status='active'
		WHERE a.assigned_by=$1 AND ($2::bigint IS NULL OR a.student_id=$2)
		AND ($3::bigint IS NULL OR a.group_id=$3) AND b.snapshot_seq>0 AND l.slide_number IS NULL
		ORDER BY b.updated_at DESC,b.id DESC LIMIT 30`
	rows, err := db.Pool.Query(ctx, query, teacher, student, group)
	if err != nil {
		return nil, worksheetError(err)
	}
	defer rows.Close()
	result := make([]StudentBoardCard, 0)
	for rows.Next() {
		var item StudentBoardCard
		if err := rows.Scan(&item.ID, &item.AttemptID, &item.Title, &item.Position, &item.UpdatedAt, &item.Preview); err != nil {
			return nil, worksheetError(err)
		}
		result = append(result, item)
	}
	return result, worksheetError(rows.Err())
}

type GroupWorkRow struct {
	ID           int64         `json:"id"`
	WorksheetID  int64         `json:"worksheet_id"`
	Title        string        `json:"worksheet_title"`
	Subject      string        `json:"subject"`
	Distribution string        `json:"distribution_id"`
	Recipients   []HomeworkRow `json:"recipients"`
}

type GroupWorkPage struct {
	Total int            `json:"total"`
	Rows  []GroupWorkRow `json:"rows"`
}

func (db *DB) ListGroupWork(ctx context.Context, teacher, group int64) (GroupWorkPage, error) {
	const query = `WITH visible AS (
  SELECT a.id,a.worksheet_id,a.student_id,s.name AS student_name,w.title AS worksheet_title,w.subject,
   a.distribution_id::text,a.status,a.due_at,p.status AS attempt_status,p.id AS attempt_id,p.submitted_at,
   false AS can_remind,
   CASE WHEN p.id IS NOT NULL THEN jsonb_build_object('saved',progress.saved,'total',progress.total) END AS progress
  FROM assignments a JOIN worksheets w ON w.id=a.worksheet_id
  JOIN teacher_students ts ON ts.teacher_id=a.assigned_by AND ts.student_id=a.student_id AND ts.status='active'
  JOIN users s ON s.id=a.student_id AND s.status='active'
  LEFT JOIN LATERAL (SELECT id,status,submitted_at FROM attempts
   WHERE assignment_id=a.id ORDER BY attempt_no DESC LIMIT 1) p ON true
  LEFT JOIN LATERAL (SELECT count(*) AS total,
   count(*) FILTER (WHERE coalesce(answer_text,'')<>'' OR (answer_data IS NOT NULL AND answer_data<>'null'::jsonb)) AS saved
   FROM attempt_answers WHERE attempt_id=p.id) progress ON p.id IS NOT NULL
  WHERE a.assigned_by=$1 AND a.group_id=$2
 ), work AS (
  SELECT max(id) AS id,worksheet_id,worksheet_title,subject,distribution_id,
   jsonb_agg(to_jsonb(visible) ORDER BY student_name,student_id) AS recipients
  FROM visible GROUP BY worksheet_id,worksheet_title,subject,distribution_id
 ) SELECT work.*,count(*) OVER () FROM work ORDER BY id DESC LIMIT 20`
	page := GroupWorkPage{Rows: make([]GroupWorkRow, 0)}
	rows, err := db.Pool.Query(ctx, query, teacher, group)
	if err != nil {
		return page, worksheetError(err)
	}
	defer rows.Close()
	for rows.Next() {
		var item GroupWorkRow
		if err := rows.Scan(&item.ID, &item.WorksheetID, &item.Title, &item.Subject, &item.Distribution, &item.Recipients, &page.Total); err != nil {
			return page, worksheetError(err)
		}
		page.Rows = append(page.Rows, item)
	}
	return page, worksheetError(rows.Err())
}
