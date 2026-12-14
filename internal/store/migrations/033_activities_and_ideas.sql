ALTER TABLE tasks ADD COLUMN activity boolean NOT NULL DEFAULT false;
ALTER TABLE tasks ADD CHECK (NOT activity OR (completed_at IS NULL AND planned_date IS NULL AND series_id IS NULL));
ALTER TABLE time_entries ADD COLUMN note text NOT NULL DEFAULT '';
ALTER TABLE time_entries ADD COLUMN timed boolean NOT NULL DEFAULT false;
ALTER TABLE accounts ADD COLUMN merge_minutes integer NOT NULL DEFAULT 5 CHECK (merge_minutes BETWEEN 0 AND 1440);
ALTER TABLE ideas ADD COLUMN title text NOT NULL DEFAULT '' CHECK (length(title) <= 240);
CREATE INDEX activity_history ON time_entries(account_id, task_id, started_at DESC);

CREATE TABLE removed_entries (
    account_id bigint NOT NULL REFERENCES accounts ON DELETE CASCADE,
    id bigint NOT NULL,
    task_id bigint NOT NULL REFERENCES tasks ON DELETE CASCADE,
    goal_id bigint REFERENCES goals ON DELETE SET NULL,
    started_at timestamptz NOT NULL,
    ended_at timestamptz NOT NULL,
    note text NOT NULL,
    timed boolean NOT NULL,
    removed_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (account_id, id)
);

CREATE OR REPLACE VIEW mission_search_documents AS
WITH documents AS (
    SELECT i.account_id, 'idea'::text AS kind, i.id::text AS ref,
        COALESCE(NULLIF(i.title,''), links.title, NULLIF(left(split_part(i.body, chr(10), 1), 180),''), files.name, 'Idee') AS title,
        concat_ws(E'\n', i.body, NULLIF(i.summary,''), links.summaries, links.descriptions, links.other_titles, files.names) AS details,
        concat_ws(E'\n', links.content, files.content) AS source_text,
        (i.archived_at IS NOT NULL OR (NOT i.pinned AND i.expires_at <= now())) AS archived,
        false AS completed, NULL::date AS day, COALESCE(i.archived_at, i.created_at) AS at,
        i.collection_id
    FROM ideas i
    JOIN LATERAL (
        SELECT (array_agg(NULLIF(title,'') ORDER BY position,id))[1] AS title,
               string_agg(NULLIF(title,''), E'\n' ORDER BY position,id) FILTER (WHERE position>1) AS other_titles,
               string_agg(summary, E'\n' ORDER BY position,id) AS summaries,
               string_agg(description, E'\n' ORDER BY position,id) AS descriptions,
               string_agg(source_text, E'\n' ORDER BY position,id) AS content
        FROM idea_links WHERE idea_id=i.id
    ) links ON true
    JOIN LATERAL (
        SELECT min(name) AS name, string_agg(concat_ws(E'\n',name,nullif(summary,'')), E'\n' ORDER BY id) AS names,
               string_agg(nullif(source_text,''), E'\n' ORDER BY id) AS content
        FROM idea_files WHERE idea_id=i.id
    ) files ON true
    UNION ALL
    SELECT assignee_id, 'task', id::text, title, notes, '', archived_at IS NOT NULL, completed_at IS NOT NULL,
        planned_date, COALESCE(archived_at, completed_at, created_at), NULL
    FROM tasks WHERE NOT activity AND deleted_at IS NULL
    UNION ALL
    SELECT a.account_id, 'goal', g.id::text, g.title, '', '', g.archived_at IS NOT NULL, false,
        NULL, COALESCE(g.archived_at, g.created_at), NULL
    FROM goals g JOIN accessible_goals a ON a.goal_id=g.id WHERE g.deleted_at IS NULL
    UNION ALL
    SELECT account_id, 'review', to_char(week_start, 'YYYY-MM-DD'), 'Reflexion ' || to_char(week_start, 'YYYY-MM-DD'),
        concat_ws(E'\n', nullif(wins,''), nullif(obstacles,''), nullif(next_steps,'')), '', false, false,
        week_start, week_start::timestamp AT TIME ZONE 'UTC', NULL
    FROM weekly_reviews WHERE wins <> '' OR obstacles <> '' OR next_steps <> ''
)
SELECT account_id,kind,ref,title,details,source_text,archived,completed,day,at,
    md5(concat_ws(chr(31), title, details, source_text)) AS fingerprint,collection_id FROM documents;
