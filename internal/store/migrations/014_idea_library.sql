ALTER TABLE ideas DROP CONSTRAINT ideas_body_check;
ALTER TABLE ideas ADD CHECK (length(body) <= 4000);

CREATE TABLE idea_links (
    idea_id bigint PRIMARY KEY REFERENCES ideas ON DELETE CASCADE,
    url text NOT NULL,
    title text NOT NULL DEFAULT '',
    description text NOT NULL DEFAULT '',
    source_text text NOT NULL DEFAULT '',
    processed_at timestamptz,
    processing_error text NOT NULL DEFAULT '',
    summary text NOT NULL DEFAULT '',
    summary_model text NOT NULL DEFAULT '',
    summary_error text NOT NULL DEFAULT ''
);

INSERT INTO idea_links (idea_id, url)
SELECT id, (regexp_match(body, '(https?://[^[:space:]<>"\[\]]+)','i'))[1]
FROM ideas WHERE body ~* 'https?://[^[:space:]<>"\[\]]+';

CREATE TABLE idea_files (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    idea_id bigint NOT NULL REFERENCES ideas ON DELETE CASCADE,
    name text NOT NULL,
    mime text NOT NULL CHECK (mime IN ('image/jpeg', 'image/png', 'image/webp', 'image/gif', 'application/pdf')),
    data bytea NOT NULL CHECK (octet_length(data) BETWEEN 1 AND 8388608),
    size integer GENERATED ALWAYS AS (octet_length(data)) STORED,
    source_text text NOT NULL DEFAULT '',
    processed_at timestamptz,
    processing_error text NOT NULL DEFAULT '',
    summary text NOT NULL DEFAULT '',
    summary_model text NOT NULL DEFAULT '',
    summary_error text NOT NULL DEFAULT ''
);
CREATE INDEX idea_files_owner ON idea_files(idea_id, id);

CREATE TABLE openrouter_settings (
    account_id bigint PRIMARY KEY REFERENCES accounts ON DELETE CASCADE,
    api_key text NOT NULL DEFAULT '',
    summary_model text NOT NULL DEFAULT '',
    embedding_model text NOT NULL DEFAULT '',
    ocr boolean NOT NULL DEFAULT false,
    generation bigint NOT NULL DEFAULT 0
);

CREATE TABLE search_embeddings (
    account_id bigint NOT NULL REFERENCES accounts ON DELETE CASCADE,
    kind text NOT NULL,
    ref text NOT NULL,
    fingerprint text NOT NULL,
    model text NOT NULL,
    generation bigint NOT NULL,
    embedding real[],
    error text NOT NULL DEFAULT '',
    processed_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (account_id, kind, ref)
);

CREATE VIEW mission_search_documents AS
WITH documents AS (
    SELECT i.account_id, 'idea'::text AS kind, i.id::text AS ref,
        COALESCE(NULLIF(l.title,''), NULLIF(left(split_part(i.body, chr(10), 1), 180),''), files.name, 'Idee') AS title,
        concat_ws(E'\n', i.body, l.summary, l.description, files.names) AS details,
        concat_ws(E'\n', l.source_text, files.content) AS source_text,
        (i.archived_at IS NOT NULL OR i.expires_at <= now()) AS archived, false AS completed, NULL::date AS day,
        COALESCE(i.archived_at, i.created_at) AS at
    FROM ideas i LEFT JOIN idea_links l ON l.idea_id=i.id
    JOIN LATERAL (
        SELECT min(name) AS name, string_agg(concat_ws(E'\n',name,nullif(summary,'')), E'\n' ORDER BY id) AS names,
               string_agg(nullif(source_text,''), E'\n' ORDER BY id) AS content
        FROM idea_files WHERE idea_id=i.id
    ) files ON true
    UNION ALL
    SELECT assignee_id, 'task', id::text, title, notes, '', archived_at IS NOT NULL, completed_at IS NOT NULL,
        planned_date, COALESCE(archived_at, completed_at, created_at)
    FROM tasks WHERE deleted_at IS NULL
    UNION ALL
    SELECT a.account_id, 'goal', g.id::text, g.title, '', '', g.archived_at IS NOT NULL, false,
        NULL, COALESCE(g.archived_at, g.created_at)
    FROM goals g JOIN accessible_goals a ON a.goal_id=g.id WHERE g.deleted_at IS NULL
    UNION ALL
    SELECT account_id, 'review', to_char(week_start, 'YYYY-MM-DD'), 'Reflexion ' || to_char(week_start, 'YYYY-MM-DD'),
        concat_ws(E'\n', nullif(wins,''), nullif(obstacles,''), nullif(next_steps,'')), '', false, false,
        week_start, week_start::timestamp AT TIME ZONE 'UTC'
    FROM weekly_reviews WHERE wins <> '' OR obstacles <> '' OR next_steps <> ''
)
SELECT documents.*, md5(concat_ws(chr(31), title, details, source_text)) AS fingerprint FROM documents;
