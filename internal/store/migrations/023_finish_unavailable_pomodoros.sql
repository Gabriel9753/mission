CREATE FUNCTION finish_pomodoro_with_task() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    boundary timestamptz := clock_timestamp();
BEGIN
    UPDATE pomodoro_phases SET
        elapsed_ms = elapsed_ms + COALESCE(GREATEST(0, floor(extract(epoch FROM (boundary - running_since)) * 1000)::bigint), 0),
        running_since = NULL,
        finished_at = boundary
    WHERE account_id = OLD.assignee_id AND task_id = OLD.id AND finished_at IS NULL;
    RETURN NEW;
END;
$$;

CREATE TRIGGER finish_pomodoro_with_task AFTER UPDATE OF archived_at, deleted_at, assignee_id ON tasks
    FOR EACH ROW WHEN (
        (OLD.archived_at IS NULL AND NEW.archived_at IS NOT NULL)
        OR (OLD.deleted_at IS NULL AND NEW.deleted_at IS NOT NULL)
        OR OLD.assignee_id IS DISTINCT FROM NEW.assignee_id
    ) EXECUTE FUNCTION finish_pomodoro_with_task();

-- Close phases left behind by archived, removed or reassigned tasks on earlier versions.
WITH unavailable AS (
    SELECT p.id, GREATEST(p.created_at, COALESCE(LEAST(t.archived_at, t.deleted_at), p.running_since, now())) AS boundary
    FROM pomodoro_phases p JOIN tasks t ON t.id = p.task_id
    WHERE p.finished_at IS NULL AND (t.archived_at IS NOT NULL OR t.deleted_at IS NOT NULL OR t.assignee_id IS DISTINCT FROM p.account_id)
)
UPDATE pomodoro_phases p SET
    elapsed_ms = elapsed_ms + COALESCE(GREATEST(0, floor(extract(epoch FROM (u.boundary - p.running_since)) * 1000)::bigint), 0),
    running_since = NULL,
    finished_at = u.boundary
FROM unavailable u WHERE p.id = u.id;
