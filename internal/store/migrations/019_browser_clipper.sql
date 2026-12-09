ALTER TABLE sessions ADD COLUMN scope text NOT NULL DEFAULT 'web'
    CHECK (scope IN ('web', 'clipper'));

ALTER TABLE ideas DROP CONSTRAINT ideas_body_check,
    ADD CONSTRAINT ideas_body_check CHECK (octet_length(body) <= 131072);
