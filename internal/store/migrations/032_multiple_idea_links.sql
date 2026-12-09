ALTER TABLE idea_links ADD COLUMN id bigint GENERATED ALWAYS AS IDENTITY;
ALTER TABLE idea_links ADD COLUMN position integer NOT NULL DEFAULT 1;
ALTER TABLE idea_links DROP CONSTRAINT idea_links_pkey;
ALTER TABLE idea_links ADD PRIMARY KEY (id);
CREATE INDEX idea_links_order ON idea_links(idea_id, position, id);
CREATE INDEX idea_links_preview_queue ON idea_links(id) WHERE processed_at IS NULL;

CREATE OR REPLACE VIEW mission_search_documents AS
WITH documents AS (
    SELECT i.account_id, 'idea'::text AS kind, i.id::text AS ref,
        COALESCE(links.title, NULLIF(left(split_part(i.body, chr(10), 1), 180),''), files.name, 'Idee') AS title,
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
    FROM tasks WHERE deleted_at IS NULL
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
