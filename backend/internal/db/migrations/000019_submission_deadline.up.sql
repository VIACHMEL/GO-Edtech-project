-- NULL means the old submission did not record whether a deadline existed.
ALTER TABLE attempts ADD COLUMN had_deadline BOOLEAN;
-- A saved late flag proves that the submission had a deadline. Do not guess
-- the remaining history from an assignment's current (possibly moved) due_at.
UPDATE attempts SET had_deadline=TRUE WHERE submitted_at IS NOT NULL AND is_late;
