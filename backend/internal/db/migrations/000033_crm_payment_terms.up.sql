-- Hints for new payments only. Unknown old terms stay NULL; do not touch the ledger.
ALTER TABLE crm_students
    ADD COLUMN lesson_minutes INTEGER CHECK (lesson_minutes BETWEEN 1 AND 1440),
    ADD COLUMN package_lessons INTEGER CHECK (package_lessons BETWEEN 1 AND 365);
