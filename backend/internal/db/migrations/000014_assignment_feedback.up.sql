ALTER TABLE assignments
    ADD COLUMN feedback_mode TEXT NOT NULL DEFAULT 'teacher_review'
    CHECK (feedback_mode IN ('teacher_review', 'immediate'));
