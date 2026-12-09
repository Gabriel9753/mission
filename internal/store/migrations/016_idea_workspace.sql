ALTER TABLE idea_files ADD COLUMN inline_key uuid;
UPDATE idea_files SET inline_key=gen_random_uuid() WHERE mime LIKE 'image/%';
CREATE UNIQUE INDEX idea_files_inline_key ON idea_files(idea_id, inline_key);

CREATE TABLE idea_notes (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    idea_id bigint NOT NULL REFERENCES ideas ON DELETE CASCADE,
    body text NOT NULL CHECK (octet_length(body) BETWEEN 1 AND 1200),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idea_notes_by_idea ON idea_notes(idea_id, id);

ALTER TABLE idea_links ADD COLUMN video_url text NOT NULL DEFAULT '';

-- These previews were created from the watch-page shell, before video input was supported.
UPDATE idea_links SET processed_at=NULL, source_text='', description='', processing_error='',
    summary='', summary_model='', summary_error=''
WHERE url ~* '^https?://((www\.|m\.|music\.)?youtube\.com\.?|(www\.)?youtube-nocookie\.com\.?|(www\.)?youtu\.be\.?)(:[0-9]+)?/';
