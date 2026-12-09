CREATE TABLE task_series (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    account_id bigint NOT NULL REFERENCES accounts ON DELETE CASCADE,
    title text NOT NULL,
    notes text NOT NULL,
    goal_id bigint,
    start_date date NOT NULL,
    end_date date,
    frequency text NOT NULL CHECK (frequency IN ('daily', 'weekly', 'monthly')),
    repeat_every smallint NOT NULL CHECK (repeat_every BETWEEN 1 AND 365),
    weekdays smallint[] NOT NULL,
    FOREIGN KEY (account_id, goal_id) REFERENCES goals (account_id, id)
);
CREATE INDEX task_series_account_idx ON task_series (account_id, start_date);

ALTER TABLE tasks ADD COLUMN series_id bigint REFERENCES task_series;
ALTER TABLE tasks ADD COLUMN series_day date;
ALTER TABLE tasks ADD COLUMN series_exception boolean NOT NULL DEFAULT false;
ALTER TABLE tasks ADD CHECK ((series_id IS NULL) = (series_day IS NULL));
ALTER TABLE tasks ADD UNIQUE (series_id, series_day);
