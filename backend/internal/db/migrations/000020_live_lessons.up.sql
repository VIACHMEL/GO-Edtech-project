ALTER TABLE lessons ADD COLUMN started_at TIMESTAMPTZ;

ALTER TABLE assignments
    ADD COLUMN lesson_id BIGINT REFERENCES lessons(id),
    ADD COLUMN lesson_task_id BIGINT REFERENCES tasks(id),
    ADD CONSTRAINT assignment_lesson_task_scope CHECK (lesson_task_id IS NULL OR lesson_id IS NOT NULL);

CREATE UNIQUE INDEX assignments_lesson_worksheet ON assignments(lesson_id, worksheet_id)
    WHERE lesson_id IS NOT NULL;
CREATE UNIQUE INDEX assignments_lesson_task ON assignments(lesson_id, lesson_task_id)
    WHERE lesson_task_id IS NOT NULL;
CREATE INDEX assignments_lesson_generated ON assignments(worksheet_id)
    WHERE lesson_task_id IS NOT NULL;
