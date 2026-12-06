ALTER TABLE journal_student_profiles
    DROP COLUMN weekly_minutes,
    DROP CONSTRAINT journal_student_profiles_rate_kopecks_check,
    ADD CONSTRAINT journal_student_profiles_rate_kopecks_check CHECK (rate_kopecks BETWEEN 0 AND 99999999);
