ALTER TABLE goals DROP CONSTRAINT goals_color_check;
ALTER TABLE goals ADD CHECK (color IN ('green', 'blue', 'amber', 'rose', 'violet', 'teal', 'cyan', 'lime', 'orange', 'pink', 'red', 'indigo', 'slate'));
ALTER TABLE goals ADD COLUMN deleted_at timestamptz;

ALTER TABLE tasks ADD COLUMN color text CHECK (color IN ('green', 'blue', 'amber', 'rose', 'violet', 'teal', 'cyan', 'lime', 'orange', 'pink', 'red', 'indigo', 'slate'));
ALTER TABLE tasks ADD COLUMN archived_at timestamptz;
CREATE INDEX tasks_open_by_date ON tasks (assignee_id, planned_date) WHERE completed_at IS NULL AND deleted_at IS NULL AND archived_at IS NULL;
CREATE INDEX tasks_title_history ON tasks (assignee_id, lower(title)) WHERE deleted_at IS NULL;

ALTER TABLE task_series ADD COLUMN color text CHECK (color IN ('green', 'blue', 'amber', 'rose', 'violet', 'teal', 'cyan', 'lime', 'orange', 'pink', 'red', 'indigo', 'slate'));
ALTER TABLE task_series ADD COLUMN month_at_end boolean NOT NULL DEFAULT false;
ALTER TABLE task_series ADD COLUMN short_months boolean NOT NULL DEFAULT false;
ALTER TABLE task_series ADD COLUMN skip_dates date[] NOT NULL DEFAULT '{}';

ALTER TABLE accounts ADD COLUMN focus_tree boolean NOT NULL DEFAULT true;
ALTER TABLE accounts ADD COLUMN focus_station text NOT NULL DEFAULT 'lofi-dusk'
    CHECK (focus_station IN ('lofi-dusk', 'lofi-study', 'brown', 'pink', 'white'));
ALTER TABLE accounts ADD COLUMN focus_volume integer NOT NULL DEFAULT 25 CHECK (focus_volume BETWEEN 0 AND 100);

CREATE TABLE ideas (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    account_id bigint NOT NULL REFERENCES accounts ON DELETE CASCADE,
    body text NOT NULL CHECK (length(body) BETWEEN 1 AND 4000),
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL DEFAULT (now() + interval '336 hours'),
    archived_at timestamptz,
    pinned boolean NOT NULL DEFAULT false,
    completed boolean NOT NULL DEFAULT false,
    task_id bigint REFERENCES tasks ON DELETE SET NULL
);
CREATE INDEX ideas_feed_idx ON ideas (account_id, pinned DESC, created_at DESC, id DESC) WHERE archived_at IS NULL;
