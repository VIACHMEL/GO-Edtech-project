CREATE TABLE board_presentations (
    board_id BIGINT PRIMARY KEY REFERENCES boards(id) ON DELETE CASCADE,
    filename TEXT NOT NULL CHECK (char_length(filename) BETWEEN 1 AND 180),
    original BYTEA NOT NULL CHECK (octet_length(original) BETWEEN 1 AND 10485760),
    selected_slide SMALLINT NOT NULL DEFAULT 1 CHECK (selected_slide BETWEEN 1 AND 30)
);

ALTER TABLE boards
    ADD COLUMN presentation_parent_id BIGINT REFERENCES board_presentations(board_id) ON DELETE CASCADE;

CREATE INDEX boards_presentation_parent ON boards(presentation_parent_id)
    WHERE presentation_parent_id IS NOT NULL;

ALTER TABLE board_links
    ADD COLUMN slide_number SMALLINT CHECK (slide_number BETWEEN 1 AND 30),
    DROP CONSTRAINT board_links_attempt_id_worksheet_item_id_key,
    ADD CONSTRAINT board_links_attempt_position_slide_key
        UNIQUE NULLS NOT DISTINCT (attempt_id, worksheet_item_id, slide_number);
