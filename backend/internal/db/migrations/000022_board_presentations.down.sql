DELETE FROM boards WHERE presentation_parent_id IS NOT NULL;

ALTER TABLE board_links
    DROP CONSTRAINT board_links_attempt_position_slide_key,
    DROP COLUMN slide_number,
    ADD CONSTRAINT board_links_attempt_id_worksheet_item_id_key
        UNIQUE NULLS NOT DISTINCT (attempt_id, worksheet_item_id);

ALTER TABLE boards DROP COLUMN presentation_parent_id;
DROP TABLE board_presentations;
