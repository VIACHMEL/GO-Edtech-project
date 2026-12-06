ALTER TABLE journal_student_profiles
    ADD COLUMN weekly_minutes INTEGER CHECK (weekly_minutes BETWEEN 0 AND 10080),
    DROP CONSTRAINT journal_student_profiles_rate_kopecks_check,
    ADD CONSTRAINT journal_student_profiles_rate_kopecks_check CHECK (rate_kopecks BETWEEN 0 AND 10000000000);
