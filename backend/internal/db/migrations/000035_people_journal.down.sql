-- Reject rollback if it would truncate an existing study plan.
ALTER TABLE journal_student_profiles DROP CONSTRAINT journal_student_profiles_weekly_plan_check,
  ADD CONSTRAINT journal_student_profiles_weekly_plan_check CHECK (char_length(weekly_plan) <= 120);
ALTER TABLE teacher_students DROP COLUMN note_updated_at;
