ALTER TABLE teacher_students
    ADD COLUMN phone TEXT NOT NULL DEFAULT '' CHECK (char_length(phone) <= 60),
    ADD COLUMN telegram TEXT NOT NULL DEFAULT '' CHECK (char_length(telegram) <= 64),
    ADD COLUMN program TEXT NOT NULL DEFAULT '' CHECK (char_length(program) <= 120),
    ADD COLUMN note TEXT NOT NULL DEFAULT '' CHECK (char_length(note) <= 3000),
    ADD COLUMN avatar_color TEXT NOT NULL DEFAULT ''
        CHECK (avatar_color IN ('', 'sand', 'sage', 'lilac', 'blue', 'rose'));

ALTER TABLE groups ADD COLUMN exam TEXT NOT NULL DEFAULT '' CHECK (exam IN ('', 'oge', 'ege'));
