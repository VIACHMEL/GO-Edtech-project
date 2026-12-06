DROP TABLE journal_covers;

UPDATE journal_lesson_entries SET status='planned' WHERE status='rescheduled';
UPDATE journal_lesson_entries SET status='cancelled' WHERE status='no_show';
UPDATE journal_lesson_entries SET payment='unpaid' WHERE payment='partial';
ALTER TABLE journal_lesson_entries
    DROP CONSTRAINT journal_lesson_entries_status_check,
    DROP CONSTRAINT journal_lesson_entries_payment_check,
    ADD CONSTRAINT journal_lesson_entries_status_check CHECK (status IN ('planned','trial','completed','cancelled')),
    ADD CONSTRAINT journal_lesson_entries_payment_check CHECK (payment IN ('unmarked','paid','unpaid'));
