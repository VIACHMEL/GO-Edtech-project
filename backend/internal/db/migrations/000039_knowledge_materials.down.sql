-- Refuse to discard documents when reverting. Move them out before running this migration.
ALTER TABLE knowledge_videos ALTER COLUMN video_url SET NOT NULL;
DROP TABLE knowledge_material_files;
ALTER TABLE knowledge_videos
    DROP CONSTRAINT knowledge_exam,
    DROP COLUMN task_number,
    DROP COLUMN subject,
    DROP COLUMN exam_type;
