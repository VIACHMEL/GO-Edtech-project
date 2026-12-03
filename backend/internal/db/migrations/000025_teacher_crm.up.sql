CREATE TABLE crm_settings (
    teacher_id BIGINT PRIMARY KEY REFERENCES users(id),
    monthly_goal_minor BIGINT NOT NULL DEFAULT 0 CHECK (monthly_goal_minor BETWEEN 0 AND 10000000000),
    weekly_goal_minutes INTEGER NOT NULL DEFAULT 0 CHECK (weekly_goal_minutes BETWEEN 0 AND 10080)
);

CREATE TABLE crm_students (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    teacher_id BIGINT NOT NULL REFERENCES users(id),
    platform_student_id BIGINT,
    name TEXT NOT NULL CHECK (char_length(btrim(name)) BETWEEN 1 AND 120),
    subject TEXT NOT NULL DEFAULT '' CHECK (char_length(subject) <= 100),
    telegram TEXT NOT NULL DEFAULT '' CHECK (char_length(telegram) <= 120),
    vk TEXT NOT NULL DEFAULT '' CHECK (char_length(vk) <= 120),
    phone TEXT NOT NULL DEFAULT '' CHECK (char_length(phone) <= 60),
    parent_contact TEXT NOT NULL DEFAULT '' CHECK (char_length(parent_contact) <= 180),
    note TEXT NOT NULL DEFAULT '' CHECK (char_length(note) <= 2000),
    status TEXT NOT NULL CHECK (status IN ('active', 'paused', 'completed', 'prospect')),
    billing TEXT NOT NULL CHECK (billing IN ('hourly', 'package')),
    started_on DATE,
    ended_on DATE,
    rate_minor BIGINT NOT NULL CHECK (rate_minor BETWEEN 0 AND 10000000000),
    weekly_minutes INTEGER NOT NULL CHECK (weekly_minutes BETWEEN 0 AND 10080),
    revision INTEGER NOT NULL DEFAULT 1 CHECK (revision > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (teacher_id, id),
    UNIQUE (teacher_id, platform_student_id),
    FOREIGN KEY (teacher_id, platform_student_id) REFERENCES teacher_students(teacher_id, student_id)
        ON DELETE SET NULL (platform_student_id),
    CHECK (ended_on IS NULL OR (started_on IS NOT NULL AND ended_on >= started_on))
);

CREATE TABLE crm_entries (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    teacher_id BIGINT NOT NULL REFERENCES users(id),
    student_id BIGINT,
    request_id UUID NOT NULL,
    request_digest BYTEA NOT NULL CHECK (octet_length(request_digest) = 32),
    kind TEXT NOT NULL CHECK (kind IN ('lesson', 'payment', 'expense')),
    occurred_on DATE NOT NULL,
    amount_minor BIGINT NOT NULL CHECK (amount_minor BETWEEN 0 AND 10000000000),
    duration_minutes INTEGER,
    lesson_status TEXT,
    lesson_rate_minor BIGINT CHECK (lesson_rate_minor BETWEEN 0 AND 10000000000),
    fixed_charge BOOLEAN NOT NULL DEFAULT false,
    category TEXT NOT NULL DEFAULT '' CHECK (char_length(category) <= 100),
    payment_method TEXT NOT NULL DEFAULT '' CHECK (char_length(payment_method) <= 100),
    note TEXT NOT NULL DEFAULT '' CHECK (char_length(note) <= 2000),
    revision INTEGER NOT NULL DEFAULT 1 CHECK (revision > 0),
    voided_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (teacher_id, request_id),
    FOREIGN KEY (teacher_id, student_id) REFERENCES crm_students(teacher_id, id),
    CHECK (
        (kind = 'lesson' AND student_id IS NOT NULL
            AND duration_minutes IS NOT NULL AND duration_minutes BETWEEN 1 AND 1440
            AND lesson_status IS NOT NULL AND lesson_status IN ('planned', 'held', 'canceled', 'no_show')
            AND lesson_rate_minor IS NOT NULL AND category = '' AND payment_method = '')
        OR
        (kind = 'payment' AND student_id IS NOT NULL AND amount_minor > 0
            AND duration_minutes IS NULL AND lesson_status IS NULL AND lesson_rate_minor IS NULL
            AND NOT fixed_charge AND category = '')
        OR
        (kind = 'expense' AND amount_minor > 0 AND btrim(category) <> ''
            AND duration_minutes IS NULL AND lesson_status IS NULL AND lesson_rate_minor IS NULL AND NOT fixed_charge)
    )
);

CREATE INDEX crm_entries_teacher_period_idx ON crm_entries(teacher_id, occurred_on DESC, id DESC)
    WHERE voided_at IS NULL;
CREATE INDEX crm_entries_student_period_idx ON crm_entries(teacher_id, student_id, occurred_on DESC)
    WHERE voided_at IS NULL AND student_id IS NOT NULL;
