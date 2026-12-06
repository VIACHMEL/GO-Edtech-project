package crm

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
	"github.com/jackc/pgx/v5"
)

type EntriesPage struct {
	Entries []Entry `json:"entries"`
	Next    string  `json:"next,omitempty"`
}

const entryProjection = `
SELECT e.id,e.kind,e.student_id,COALESCE(s.name,''),e.occurred_on::text,e.amount_minor,
 e.duration_minutes,COALESCE(e.lesson_status,''),e.lesson_rate_minor,e.fixed_charge,
 e.category,e.payment_method,e.note,e.revision,e.voided_at IS NOT NULL,e.expense_type,e.purpose
FROM crm_entries e LEFT JOIN crm_students s ON s.teacher_id=e.teacher_id AND s.id=e.student_id
`

func readEntry(row pgx.Row) (Entry, error) {
	var e Entry
	err := row.Scan(&e.ID, &e.Kind, &e.StudentID, &e.StudentName, &e.OccurredOn, &e.AmountMinor, &e.DurationMinutes,
		&e.LessonStatus, &e.LessonRateMinor, &e.FixedCharge, &e.Category, &e.PaymentMethod, &e.Note, &e.Revision, &e.Voided,
		&e.ExpenseType, &e.Purpose)
	return e, storageError(err)
}

func (s Store) Entries(ctx context.Context, teacher int64, period Period, kind string, student int64, before string, limit int, category string) (EntriesPage, error) {
	result := EntriesPage{Entries: make([]Entry, 0)}
	if err := period.Validate(); err != nil {
		return result, err
	}
	if limit < 1 || limit > 100 || student < 0 || !clean(&category, 100) || (category != "" && kind != "expense") ||
		(kind != "" && kind != "lesson" && kind != "payment" && kind != "expense") {
		return result, invalid("Проверьте фильтры журнала")
	}
	if student != 0 {
		if _, err := s.studentRate(ctx, teacher, student); err != nil {
			return result, err
		}
	}
	var cursorID int64
	cursorDay := period.To
	if before != "" {
		day, id, found := strings.Cut(before, ":")
		parsed, err := strconv.ParseInt(id, 10, 64)
		if !found || err != nil || parsed < 1 || day < period.From || day > period.To {
			return result, invalid("Некорректная страница журнала")
		}
		if _, err := ParseDate(day); err != nil {
			return result, err
		}
		cursorID, cursorDay = parsed, day
	}
	rows, err := s.DB.Pool.Query(ctx, entryProjection+`WHERE e.teacher_id=$1 AND e.voided_at IS NULL
 AND e.occurred_on BETWEEN $2::text::date AND $3::text::date
 AND ($4='' OR e.kind=$4) AND ($5=0 OR e.student_id=$5)
 AND ($7=0 OR (e.occurred_on,e.id)<($6::text::date,$7)) AND ($9='' OR e.category=$9)
ORDER BY e.occurred_on DESC,e.id DESC LIMIT $8`, teacher, period.From, period.To, kind, student, cursorDay, cursorID, limit+1, category)
	if err != nil {
		return result, storageError(err)
	}
	result.Entries, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Entry, error) { return readEntry(row) })
	if err != nil {
		return result, storageError(err)
	}
	if len(result.Entries) > limit {
		last := result.Entries[limit-1]
		result.Next = last.OccurredOn + ":" + strconv.FormatInt(last.ID, 10)
		result.Entries = result.Entries[:limit]
	}
	return result, nil
}

func (s Store) Entry(ctx context.Context, teacher, id int64) (Entry, error) {
	return readEntry(s.DB.Pool.QueryRow(ctx, entryProjection+"WHERE e.teacher_id=$1 AND e.id=$2", teacher, id))
}

func creationDigest(input EntryInput) []byte {
	data, _ := json.Marshal(input)
	sum := sha256.Sum256(data)
	return sum[:]
}

func (s Store) receipt(ctx context.Context, teacher int64, key string, digest []byte) (int64, error) {
	var id int64
	var match bool
	err := s.DB.Pool.QueryRow(ctx, `SELECT id,request_digest=$3 FROM crm_entries
 WHERE teacher_id=$1 AND request_id=$2::text::uuid`, teacher, key, digest).Scan(&id, &match)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, storageError(err)
	}
	if !match {
		return 0, db.ErrConflict
	}
	return id, nil
}

func entryArgs(teacher int64, input EntryInput) pgx.NamedArgs {
	return pgx.NamedArgs{"teacher": teacher, "student": input.StudentID, "kind": input.Kind,
		"day": input.OccurredOn, "duration": input.DurationMinutes, "status": input.LessonStatus,
		"category": input.Category, "method": input.PaymentMethod, "note": input.Note,
		"revision": input.Revision, "expense_type": input.ExpenseType, "purpose": input.Purpose}
}

func (s Store) CreateEntry(ctx context.Context, teacher int64, input EntryInput) (Entry, error) {
	if err := input.validate(true); err != nil {
		return Entry{}, err
	}
	digest := creationDigest(input)
	prior, err := s.receipt(ctx, teacher, input.RequestID, digest)
	if err != nil {
		return Entry{}, err
	}
	if prior != 0 {
		return s.Entry(ctx, teacher, prior)
	}

	args := entryArgs(teacher, input)
	args["request"], args["digest"] = input.RequestID, digest
	args["rate"], args["fixed"] = nil, false
	if input.Kind == "lesson" {
		rate, err := s.studentRate(ctx, teacher, *input.StudentID)
		if err != nil {
			return Entry{}, err
		}
		amount, fixed, err := lessonCharge(input, rate)
		if err != nil {
			return Entry{}, err
		}
		args["rate"], args["amount"], args["fixed"] = rate, amount, fixed
	} else {
		args["amount"] = *input.AmountMinor
	}
	var id int64
	err = s.DB.Pool.QueryRow(ctx, `INSERT INTO crm_entries(teacher_id,student_id,request_id,request_digest,kind,
 occurred_on,amount_minor,duration_minutes,lesson_status,lesson_rate_minor,fixed_charge,category,payment_method,note,expense_type,purpose)
VALUES(@teacher,@student,@request::text::uuid,@digest,@kind,@day::text::date,@amount,@duration,
 NULLIF(@status,''),@rate,@fixed,@category,@method,@note,@expense_type,@purpose)
ON CONFLICT(teacher_id,request_id) DO NOTHING RETURNING id`, args).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		id, err = s.receipt(ctx, teacher, input.RequestID, digest)
	}
	if err != nil {
		return Entry{}, storageError(err)
	}
	return s.Entry(ctx, teacher, id)
}

func sameStudent(a, b *int64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func (s Store) UpdateEntry(ctx context.Context, teacher, id int64, input EntryInput) (Entry, error) {
	if err := input.validate(false); err != nil {
		return Entry{}, err
	}
	entry, err := s.Entry(ctx, teacher, id)
	if err != nil {
		return Entry{}, err
	}
	if entry.Voided || entry.Revision != input.Revision {
		return Entry{}, db.ErrRevisionConflict
	}
	if entry.Kind != input.Kind || !sameStudent(entry.StudentID, input.StudentID) {
		return Entry{}, invalid("Чтобы исправить тип записи или ученика, отмените запись и создайте новую")
	}
	args := entryArgs(teacher, input)
	args["id"], args["fixed"] = id, false
	if input.Kind == "lesson" {
		amount, fixed, err := lessonCharge(input, *entry.LessonRateMinor)
		if err != nil {
			return Entry{}, err
		}
		args["amount"], args["fixed"] = amount, fixed
	} else {
		args["amount"] = *input.AmountMinor
	}
	tag, err := s.DB.Pool.Exec(ctx, `UPDATE crm_entries SET occurred_on=@day::text::date,amount_minor=@amount,
 duration_minutes=@duration,lesson_status=NULLIF(@status,''),fixed_charge=@fixed,category=@category,
 payment_method=@method,note=@note,expense_type=@expense_type,purpose=@purpose,revision=revision+1,updated_at=now()
WHERE teacher_id=@teacher AND id=@id AND revision=@revision AND voided_at IS NULL`, args)
	if err != nil {
		return Entry{}, storageError(err)
	}
	if tag.RowsAffected() == 0 {
		return Entry{}, db.ErrRevisionConflict
	}
	return s.Entry(ctx, teacher, id)
}

func (s Store) VoidEntry(ctx context.Context, teacher, id int64, revision int) error {
	if revision < 1 {
		return invalid("Укажите актуальную ревизию записи")
	}
	tag, err := s.DB.Pool.Exec(ctx, `UPDATE crm_entries SET voided_at=now(),revision=revision+1,updated_at=now()
WHERE teacher_id=$1 AND id=$2 AND revision=$3 AND voided_at IS NULL`, teacher, id, revision)
	if err != nil {
		return storageError(err)
	}
	if tag.RowsAffected() != 0 {
		return nil
	}
	entry, err := s.Entry(ctx, teacher, id)
	if err != nil {
		return err
	}
	if entry.Voided {
		return nil
	}
	return db.ErrRevisionConflict
}
