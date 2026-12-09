ALTER TABLE idea_links
    ADD COLUMN thumbnail bytea CHECK (octet_length(thumbnail) BETWEEN 1 AND 524288),
    ADD COLUMN thumbnail_checked boolean NOT NULL DEFAULT false;

CREATE INDEX idea_links_thumbnail_queue ON idea_links(idea_id)
    WHERE processed_at IS NOT NULL AND NOT thumbnail_checked;
