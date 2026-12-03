CREATE TABLE journal_student_profiles (
    teacher_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    student_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    weekly_plan TEXT NOT NULL DEFAULT '' CHECK (char_length(weekly_plan) <= 120),
    rate_kopecks BIGINT CHECK (rate_kopecks BETWEEN 0 AND 99999999),
    revision BIGINT NOT NULL DEFAULT 1 CHECK (revision > 0),
    PRIMARY KEY (teacher_id, student_id)
);

CREATE TABLE journal_lesson_entries (
    lesson_id BIGINT NOT NULL REFERENCES lessons(id) ON DELETE CASCADE,
    student_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    status TEXT NOT NULL DEFAULT 'planned' CHECK (status IN ('planned','trial','completed','cancelled')),
    payment TEXT NOT NULL DEFAULT 'unmarked' CHECK (payment IN ('unmarked','paid','unpaid')),
    homework_id BIGINT REFERENCES assignments(id) ON DELETE SET NULL,
    revision BIGINT NOT NULL DEFAULT 0 CHECK (revision >= 0),
    PRIMARY KEY (lesson_id, student_id)
);

CREATE TABLE journal_materials (
    id BIGSERIAL PRIMARY KEY,
    lesson_id BIGINT NOT NULL,
    student_id BIGINT NOT NULL,
    name TEXT NOT NULL CHECK (char_length(name) BETWEEN 1 AND 200),
    mime TEXT NOT NULL,
    data BYTEA NOT NULL CHECK (octet_length(data) BETWEEN 1 AND 10485760),
    shared BOOLEAN NOT NULL DEFAULT FALSE,
    FOREIGN KEY (lesson_id, student_id) REFERENCES journal_lesson_entries(lesson_id, student_id) ON DELETE CASCADE
);

CREATE INDEX journal_materials_lesson_student ON journal_materials(lesson_id, student_id, id);
CREATE INDEX journal_lesson_entries_homework ON journal_lesson_entries(homework_id) WHERE homework_id IS NOT NULL;
