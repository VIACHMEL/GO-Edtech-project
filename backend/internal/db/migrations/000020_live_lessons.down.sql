DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM lessons WHERE started_at IS NOT NULL)
       OR EXISTS (SELECT 1 FROM assignments WHERE lesson_id IS NOT NULL) THEN
        RAISE EXCEPTION 'Cannot remove live lessons with recorded activity';
    END IF;
END $$;

DROP INDEX assignments_lesson_generated;
DROP INDEX assignments_lesson_task;
DROP INDEX assignments_lesson_worksheet;
ALTER TABLE assignments DROP CONSTRAINT assignment_lesson_task_scope,
    DROP COLUMN lesson_task_id, DROP COLUMN lesson_id;
ALTER TABLE lessons DROP COLUMN started_at;
