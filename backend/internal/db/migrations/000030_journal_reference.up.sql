ALTER TABLE journal_lesson_entries
    DROP CONSTRAINT journal_lesson_entries_status_check,
    DROP CONSTRAINT journal_lesson_entries_payment_check,
    ADD CONSTRAINT journal_lesson_entries_status_check CHECK (status IN ('planned','trial','completed','cancelled','rescheduled','no_show')),
    ADD CONSTRAINT journal_lesson_entries_payment_check CHECK (payment IN ('unmarked','paid','partial','unpaid'));

CREATE TABLE journal_covers (
    teacher_id BIGINT NOT NULL,
    student_id BIGINT NOT NULL,
    mime TEXT NOT NULL CHECK (mime IN ('image/png','image/jpeg')),
    data BYTEA NOT NULL CHECK (octet_length(data) BETWEEN 1 AND 5242880),
    PRIMARY KEY (teacher_id, student_id),
    FOREIGN KEY (teacher_id, student_id) REFERENCES teacher_students(teacher_id, student_id) ON DELETE CASCADE
);
