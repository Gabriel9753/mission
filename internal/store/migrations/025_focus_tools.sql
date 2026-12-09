ALTER TABLE task_pomodoros DROP CONSTRAINT task_pomodoros_sound_check;
ALTER TABLE task_pomodoros ADD CONSTRAINT task_pomodoros_sound_check
    CHECK (sound IN ('soft', 'bell', 'wood', 'glass', 'chord', 'off'));

CREATE TABLE task_checklist_steps (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    task_id bigint NOT NULL REFERENCES tasks ON DELETE CASCADE,
    title text NOT NULL CHECK (char_length(btrim(title)) BETWEEN 1 AND 240),
    done boolean NOT NULL DEFAULT false,
    request_key uuid,
    UNIQUE (task_id, request_key)
);
