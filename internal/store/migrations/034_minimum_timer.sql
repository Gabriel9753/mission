ALTER TABLE accounts ADD COLUMN minimum_timer_minutes integer NOT NULL DEFAULT 0
    CHECK (minimum_timer_minutes BETWEEN 0 AND 1440);

-- Resuming a timer must never discard an already saved block if the preference changed.
ALTER TABLE time_entries ADD COLUMN resumed boolean NOT NULL DEFAULT false;

CREATE FUNCTION discard_short_timer() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    DELETE FROM time_entries e USING accounts a
    WHERE e.id = NEW.id AND a.id = NEW.account_id AND a.minimum_timer_minutes > 0
      AND NEW.ended_at - NEW.started_at < make_interval(mins => a.minimum_timer_minutes);
    IF FOUND THEN
        -- A switch still breaks the chain of consecutive timers, even if discarded.
        UPDATE time_entries SET timed = false
        WHERE id = (SELECT id FROM time_entries WHERE account_id = NEW.account_id
                    AND ended_at <= NEW.started_at ORDER BY started_at DESC LIMIT 1)
          AND task_id <> NEW.task_id AND timed;
    END IF;
    RETURN NULL;
END;
$$;

CREATE TRIGGER trim_short_timer AFTER UPDATE OF ended_at ON time_entries
FOR EACH ROW WHEN (OLD.ended_at IS NULL AND NEW.ended_at IS NOT NULL AND NEW.timed AND NOT NEW.resumed)
EXECUTE FUNCTION discard_short_timer();
