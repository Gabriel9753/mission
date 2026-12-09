CREATE TABLE task_pomodoros (
    account_id bigint NOT NULL REFERENCES accounts ON DELETE CASCADE,
    task_id bigint NOT NULL REFERENCES tasks ON DELETE CASCADE,
    enabled boolean NOT NULL DEFAULT false,
    work_minutes integer NOT NULL DEFAULT 25 CHECK (work_minutes BETWEEN 1 AND 180),
    break_minutes integer NOT NULL DEFAULT 5 CHECK (break_minutes BETWEEN 1 AND 60),
    sound text NOT NULL DEFAULT 'soft' CHECK (sound IN ('soft', 'bell', 'off')),
    PRIMARY KEY (account_id, task_id)
);

CREATE TABLE pomodoro_phases (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    account_id bigint NOT NULL,
    task_id bigint NOT NULL,
    kind text NOT NULL CHECK (kind IN ('work', 'break')),
    target_seconds integer NOT NULL CHECK (target_seconds > 0),
    elapsed_ms bigint NOT NULL DEFAULT 0 CHECK (elapsed_ms >= 0),
    created_at timestamptz NOT NULL,
    running_since timestamptz,
    finished_at timestamptz CHECK (finished_at IS NULL OR running_since IS NULL),
    FOREIGN KEY (account_id, task_id) REFERENCES task_pomodoros ON DELETE CASCADE
);

CREATE UNIQUE INDEX pomodoro_open_phase ON pomodoro_phases (account_id, task_id) WHERE finished_at IS NULL;
CREATE INDEX pomodoro_phase_history ON pomodoro_phases (account_id, created_at);

-- Every way of stopping a task timer checkpoints the active Pomodoro work period.
-- Later edits to the time log cannot retroactively change the Pomodoro duration.
CREATE FUNCTION pause_pomodoro_with_timer() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE pomodoro_phases SET
        elapsed_ms = elapsed_ms + GREATEST(0, floor(extract(epoch FROM (NEW.ended_at - running_since)) * 1000)::bigint),
        running_since = NULL
    WHERE account_id = OLD.account_id AND task_id = OLD.task_id AND kind = 'work'
      AND finished_at IS NULL AND running_since IS NOT NULL;
    RETURN NEW;
END;
$$;

CREATE TRIGGER pause_pomodoro_with_timer AFTER UPDATE OF ended_at ON time_entries
    FOR EACH ROW WHEN (OLD.ended_at IS NULL AND NEW.ended_at IS NOT NULL)
    EXECUTE FUNCTION pause_pomodoro_with_timer();
