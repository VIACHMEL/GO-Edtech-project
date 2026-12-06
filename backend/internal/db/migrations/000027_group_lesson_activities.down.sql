-- Refuse the rollback when a group already has multiple personal assignments.
-- These attempts and their boards must be retained for database recovery.
DROP INDEX assignments_lesson_worksheet;
DROP INDEX assignments_lesson_task;

CREATE UNIQUE INDEX assignments_lesson_worksheet ON assignments(lesson_id, worksheet_id)
    WHERE lesson_id IS NOT NULL;
CREATE UNIQUE INDEX assignments_lesson_task ON assignments(lesson_id, lesson_task_id)
    WHERE lesson_task_id IS NOT NULL;
