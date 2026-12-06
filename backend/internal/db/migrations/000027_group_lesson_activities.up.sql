DROP INDEX assignments_lesson_worksheet;
DROP INDEX assignments_lesson_task;

CREATE UNIQUE INDEX assignments_lesson_worksheet ON assignments(lesson_id, worksheet_id, student_id)
    WHERE lesson_id IS NOT NULL;
CREATE UNIQUE INDEX assignments_lesson_task ON assignments(lesson_id, lesson_task_id, student_id)
    WHERE lesson_task_id IS NOT NULL;
