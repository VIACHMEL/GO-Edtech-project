ALTER TABLE teacher_students ADD COLUMN note_updated_at timestamptz;
ALTER TABLE journal_student_profiles DROP CONSTRAINT journal_student_profiles_weekly_plan_check,
  ADD CONSTRAINT journal_student_profiles_weekly_plan_check CHECK (char_length(weekly_plan) <= 2000);
