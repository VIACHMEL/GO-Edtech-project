CREATE TABLE lessons (
    id BIGSERIAL PRIMARY KEY,
    teacher_id BIGINT NOT NULL REFERENCES users(id),
    title TEXT NOT NULL CHECK (char_length(btrim(title)) BETWEEN 1 AND 120),
    start_at TIMESTAMPTZ NOT NULL,
    end_at TIMESTAMPTZ NOT NULL,
    student_id BIGINT REFERENCES users(id),
    group_id BIGINT REFERENCES groups(id),
    revision BIGINT NOT NULL DEFAULT 1 CHECK (revision > 0),
    CHECK (end_at > start_at),
    CHECK ((student_id IS NULL) <> (group_id IS NULL))
);

CREATE INDEX idx_lessons_teacher_start ON lessons(teacher_id, start_at, id);

CREATE TABLE lesson_participants (
    lesson_id BIGINT NOT NULL REFERENCES lessons(id) ON DELETE CASCADE,
    student_id BIGINT NOT NULL REFERENCES users(id),
    PRIMARY KEY (lesson_id, student_id)
);

CREATE INDEX idx_lesson_participants_student ON lesson_participants(student_id, lesson_id);
