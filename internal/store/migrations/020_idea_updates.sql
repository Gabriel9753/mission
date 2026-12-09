ALTER TABLE ideas ADD COLUMN updated_at timestamptz NOT NULL DEFAULT now(),
    ADD COLUMN summary text NOT NULL DEFAULT '',
    ADD COLUMN summary_error text NOT NULL DEFAULT '',
    ADD COLUMN summary_requested_at timestamptz;

UPDATE ideas SET updated_at = created_at;

CREATE INDEX ideas_summary_queue ON ideas(summary_requested_at, id) WHERE summary_requested_at IS NOT NULL;

CREATE OR REPLACE VIEW mission_search_documents AS
WITH documents AS (
    SELECT i.account_id, 'idea'::text AS kind, i.id::text AS ref,
        COALESCE(NULLIF(l.title,''), NULLIF(left(split_part(i.body, chr(10), 1), 180),''), files.name, 'Idee') AS title,
        concat_ws(E'\n', i.body, NULLIF(i.summary,''), l.summary, l.description, files.names) AS details,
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
