CREATE TABLE goals (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    account_id bigint NOT NULL REFERENCES accounts ON DELETE CASCADE,
    title text NOT NULL CHECK (length(title) BETWEEN 1 AND 120),
    color text NOT NULL CHECK (color IN ('green', 'blue', 'amber', 'rose', 'violet')),
    archived_at timestamptz,
    UNIQUE (account_id, id)
);

CREATE TABLE goal_targets (
    goal_id bigint NOT NULL REFERENCES goals ON DELETE CASCADE,
    week_start date NOT NULL CHECK (extract(isodow FROM week_start) = 1),
    minutes integer NOT NULL CHECK (minutes BETWEEN 0 AND 10080),
    PRIMARY KEY (goal_id, week_start)
);

CREATE TABLE tasks (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    account_id bigint NOT NULL REFERENCES accounts ON DELETE CASCADE,
    goal_id bigint,
    title text NOT NULL CHECK (length(title) BETWEEN 1 AND 240),
    notes text NOT NULL DEFAULT '',
    planned_date date,
    position bigint NOT NULL,
    completed_at timestamptz,
    UNIQUE (account_id, id),
    FOREIGN KEY (account_id, goal_id) REFERENCES goals (account_id, id)
);
CREATE INDEX tasks_plan_idx ON tasks (account_id, planned_date, position);

CREATE TABLE time_entries (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    account_id bigint NOT NULL REFERENCES accounts ON DELETE CASCADE,
    task_id bigint NOT NULL,
    goal_id bigint,
    started_at timestamptz NOT NULL,
    ended_at timestamptz,
    CHECK (ended_at IS NULL OR ended_at > started_at),
    FOREIGN KEY (account_id, task_id) REFERENCES tasks (account_id, id),
    FOREIGN KEY (account_id, goal_id) REFERENCES goals (account_id, id)
);
CREATE UNIQUE INDEX time_entries_one_running ON time_entries (account_id) WHERE ended_at IS NULL;
CREATE INDEX time_entries_period_idx ON time_entries (account_id, started_at);

CREATE TABLE weekly_reviews (
    account_id bigint NOT NULL REFERENCES accounts ON DELETE CASCADE,
    week_start date NOT NULL CHECK (extract(isodow FROM week_start) = 1),
    wins text NOT NULL,
    obstacles text NOT NULL,
    next_steps text NOT NULL,
    PRIMARY KEY (account_id, week_start)
);
