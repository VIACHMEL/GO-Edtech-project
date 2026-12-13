ALTER TABLE knowledge_videos
    ALTER COLUMN video_url DROP NOT NULL,
    ADD COLUMN exam_type TEXT NOT NULL DEFAULT '',
    ADD COLUMN subject TEXT NOT NULL DEFAULT '',
    ADD COLUMN task_number INTEGER NOT NULL DEFAULT 0,
    ADD CONSTRAINT knowledge_exam CHECK (
        (exam_type = '' AND subject = '' AND task_number = 0)
        OR (exam_type IN ('oge', 'ege') AND subject IN ('informatics', 'math') AND task_number BETWEEN 0 AND 27)
    );

CREATE TABLE knowledge_material_files (
    material_id BIGINT PRIMARY KEY REFERENCES knowledge_videos(id) ON DELETE CASCADE,
    filename TEXT NOT NULL CHECK (char_length(filename) BETWEEN 1 AND 180),
    mime TEXT NOT NULL CHECK (mime IN (
        'application/pdf',
        'application/vnd.openxmlformats-officedocument.wordprocessingml.document',
        'application/vnd.openxmlformats-officedocument.presentationml.presentation'
    )),
    original BYTEA NOT NULL CHECK (octet_length(original) BETWEEN 1 AND 10485760),
    preview BYTEA NOT NULL CHECK (octet_length(preview) BETWEEN 1 AND 2097152)
);
