package crm

import (
	"context"
	"errors"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
	"github.com/jackc/pgx/v5"
)

type StudentsPage struct {
	Students []Student `json:"students"`
	Next     int64     `json:"next,omitempty"`
}

const studentProjection = `
SELECT s.id,s.platform_student_id,s.name,s.subject,s.telegram,s.vk,s.phone,s.parent_contact,s.note,
 s.status,s.billing,COALESCE(s.started_on::text,''),COALESCE(s.ended_on::text,''),
 COALESCE(p.rate_kopecks,s.rate_minor),COALESCE(p.weekly_minutes,s.weekly_minutes),s.revision,
 balance.paid,balance.charged,balance.paid-balance.charged,balance.last_paid,balance.held,
 p.rate_kopecks IS NOT NULL,p.weekly_minutes IS NOT NULL,s.lesson_minutes,s.package_lessons,
 COALESCE(last_crm.occurred_on::text,''),last_crm.duration_minutes,last_school.start_at,last_school.minutes
FROM selected s
LEFT JOIN journal_student_profiles p ON p.teacher_id=s.teacher_id AND p.student_id=s.platform_student_id
LEFT JOIN LATERAL (
 SELECT e.occurred_on,e.duration_minutes FROM crm_entries e
 WHERE e.teacher_id=s.teacher_id AND e.student_id=s.id AND e.kind='lesson' AND e.lesson_status='held'
   AND e.voided_at IS NULL AND e.occurred_on <= $2::text::date
 ORDER BY e.occurred_on DESC,e.id DESC LIMIT 1
) last_crm ON true
LEFT JOIN LATERAL (
 -- A calendar date/length can suggest a payment; it never creates a charge.
 SELECT l.start_at,CASE WHEN l.end_at-l.start_at BETWEEN interval '1 minute' AND interval '24 hours'
   THEN floor(extract(epoch FROM l.end_at-l.start_at)/60)::integer END AS minutes
 FROM lesson_participants lp JOIN lessons l ON l.id=lp.lesson_id
 JOIN teacher_students ts ON ts.student_id=lp.student_id AND ts.teacher_id=l.teacher_id AND ts.status='active'
 JOIN users school_student ON school_student.id=ts.student_id AND school_student.status='active' AND school_student.role='student'
 LEFT JOIN journal_lesson_entries j ON j.lesson_id=l.id AND j.student_id=lp.student_id
 WHERE l.teacher_id=s.teacher_id AND lp.student_id=s.platform_student_id AND l.end_at<=now()
   AND (j.status='completed' OR (COALESCE(j.status,'planned')='planned' AND l.started_at IS NOT NULL))
 ORDER BY l.start_at DESC,l.id DESC LIMIT 1
) last_school ON true
CROSS JOIN LATERAL (
 SELECT COALESCE(sum(amount_minor) FILTER(WHERE kind='payment'),0)::bigint AS paid,
        COALESCE(sum(amount_minor) FILTER(WHERE lesson_status='held'),0)::bigint AS charged,
        COALESCE(max(occurred_on) FILTER(WHERE kind='payment')::text,'') AS last_paid,
        COALESCE(sum(duration_minutes) FILTER(WHERE lesson_status='held'),0) AS held
 FROM crm_entries e WHERE e.teacher_id=s.teacher_id AND e.student_id=s.id
 AND e.voided_at IS NULL AND e.occurred_on <= $2::text::date
) balance ORDER BY s.id
`

func readStudent(row pgx.Row) (Student, error) {
	var s Student
	err := row.Scan(&s.ID, &s.PlatformStudentID, &s.Name, &s.Subject, &s.Telegram, &s.VK, &s.Phone,
		&s.ParentContact, &s.Note, &s.Status, &s.Billing, &s.StartedOn, &s.EndedOn, &s.RateMinor, &s.WeeklyMinutes,
		&s.Revision, &s.PaidMinor, &s.ChargedMinor, &s.BalanceMinor, &s.LastPaidOn, &s.HeldMinutes,
		&s.ProfileRate, &s.ProfileHours, &s.LessonMinutes, &s.PackageLessons,
		&s.LastLessonOn, &s.LastLessonMinutes, &s.LastSchoolStartAt, &s.LastSchoolMinutes)
	return s, storageError(err)
}

func (s Store) Students(ctx context.Context, teacher, after int64, limit int, asOf string) (StudentsPage, error) {
	result := StudentsPage{Students: make([]Student, 0)}
	if after < 0 || limit < 1 || limit > 100 {
		return result, invalid("Проверьте размер страницы")
	}
	if _, err := ParseDate(asOf); err != nil {
		return result, err
	}
	rows, err := s.DB.Pool.Query(ctx, `WITH selected AS (
 SELECT * FROM crm_students WHERE teacher_id=$1 AND id>$3 ORDER BY id LIMIT $4
) `+studentProjection, teacher, asOf, after, limit+1)
	if err != nil {
		return result, storageError(err)
	}
	records, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Student, error) { return readStudent(row) })
	if err != nil {
		return result, storageError(err)
	}
	if len(records) > limit {
		result.Next = records[limit-1].ID
		records = records[:limit]
	}
	result.Students = records
	return result, nil
}

func (s Store) Student(ctx context.Context, teacher, id int64, asOf string) (Student, error) {
	if _, err := ParseDate(asOf); err != nil {
		return Student{}, err
	}
	return readStudent(s.DB.Pool.QueryRow(ctx, `WITH selected AS (
 SELECT * FROM crm_students WHERE teacher_id=$1 AND id=$3
) `+studentProjection, teacher, asOf, id))
}

func studentArgs(teacher int64, input StudentInput) pgx.NamedArgs {
	return pgx.NamedArgs{"teacher": teacher, "platform": input.PlatformStudentID, "name": input.Name, "subject": input.Subject,
		"telegram": input.Telegram, "vk": input.VK, "phone": input.Phone, "parent": input.ParentContact, "note": input.Note,
		"status": input.Status, "billing": input.Billing, "started": input.StartedOn, "ended": input.EndedOn,
		"rate": input.RateMinor, "weekly": input.WeeklyMinutes, "revision": input.Revision,
		"lesson_minutes": input.LessonMinutes, "package_lessons": input.PackageLessons}
}

const activeLink = `EXISTS (
 SELECT 1 FROM teacher_students ts JOIN users u ON u.id=ts.student_id
 WHERE ts.teacher_id=@teacher AND ts.student_id=@platform AND ts.status='active' AND u.status='active' AND u.role='student'
)`

func (s Store) CreateStudent(ctx context.Context, teacher int64, input StudentInput) (int64, error) {
	if err := input.validate(); err != nil {
		return 0, err
	}
	var id int64
	err := s.DB.Pool.QueryRow(ctx, `INSERT INTO crm_students
 (teacher_id,platform_student_id,name,subject,telegram,vk,phone,parent_contact,note,status,billing,started_on,ended_on,rate_minor,weekly_minutes,lesson_minutes,package_lessons)
SELECT @teacher,@platform,@name,@subject,@telegram,@vk,@phone,@parent,@note,@status,@billing,
 NULLIF(@started,'')::date,NULLIF(@ended,'')::date,@rate,@weekly,
 NULLIF(@lesson_minutes::integer,0),NULLIF(@package_lessons::integer,0)
WHERE (@platform::bigint IS NULL OR `+activeLink+`) RETURNING id`, studentArgs(teacher, input)).Scan(&id)
	return id, storageError(err)
}

func (s Store) UpdateStudent(ctx context.Context, teacher, id int64, input StudentInput) error {
	if err := input.validate(); err != nil {
		return err
	}
	if input.Revision < 1 {
		return invalid("Укажите актуальную ревизию карточки")
	}
	args := studentArgs(teacher, input)
	args["id"] = id
	// An existing link is retained when the teacher closes the platform relationship.
	tag, err := s.DB.Pool.Exec(ctx, `UPDATE crm_students SET platform_student_id=@platform,name=@name,subject=@subject,
 telegram=@telegram,vk=@vk,phone=@phone,parent_contact=@parent,note=@note,status=@status,billing=@billing,
 started_on=NULLIF(@started,'')::date,ended_on=NULLIF(@ended,'')::date,
 rate_minor=CASE WHEN platform_student_id=@platform AND EXISTS (
    SELECT 1 FROM journal_student_profiles p WHERE p.teacher_id=@teacher AND p.student_id=@platform AND p.rate_kopecks IS NOT NULL
 ) THEN rate_minor ELSE @rate END,
 weekly_minutes=CASE WHEN platform_student_id=@platform AND EXISTS (
    SELECT 1 FROM journal_student_profiles p WHERE p.teacher_id=@teacher AND p.student_id=@platform AND p.weekly_minutes IS NOT NULL
 ) THEN weekly_minutes ELSE @weekly END,
 lesson_minutes=CASE WHEN @lesson_minutes::integer IS NULL THEN lesson_minutes ELSE NULLIF(@lesson_minutes,0) END,
 package_lessons=CASE WHEN @package_lessons::integer IS NULL THEN package_lessons ELSE NULLIF(@package_lessons,0) END,
 revision=revision+1,updated_at=now()
WHERE teacher_id=@teacher AND id=@id AND revision=@revision
 AND (@platform::bigint IS NULL OR platform_student_id=@platform OR `+activeLink+`)`, args)
	if err != nil {
		return storageError(err)
	}
	if tag.RowsAffected() != 0 {
		return nil
	}
	var revision int
	err = s.DB.Pool.QueryRow(ctx, "SELECT revision FROM crm_students WHERE teacher_id=$1 AND id=$2", teacher, id).Scan(&revision)
	if err != nil {
		return storageError(err)
	}
	if revision != input.Revision {
		return db.ErrRevisionConflict
	}
	return db.ErrNotFound
}

func (s Store) studentRate(ctx context.Context, teacher, student int64) (int64, error) {
	var rate int64
	err := s.DB.Pool.QueryRow(ctx, `SELECT COALESCE(p.rate_kopecks,s.rate_minor) FROM crm_students s
 LEFT JOIN journal_student_profiles p ON p.teacher_id=s.teacher_id AND p.student_id=s.platform_student_id
 WHERE s.teacher_id=$1 AND s.id=$2`, teacher, student).Scan(&rate)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, db.ErrNotFound
	}
	return rate, err
}
