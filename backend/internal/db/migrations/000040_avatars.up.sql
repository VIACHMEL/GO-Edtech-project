ALTER TABLE users
    ADD COLUMN avatar SMALLINT NOT NULL DEFAULT 0,
    ADD COLUMN avatar_image BYTEA,
    ADD CONSTRAINT valid_avatar CHECK (
        (avatar BETWEEN 0 AND 10 AND avatar_image IS NULL)
        OR (avatar = -1 AND avatar_image IS NOT NULL AND octet_length(avatar_image) BETWEEN 1 AND 524288)
    );
