ALTER TABLE goals ADD COLUMN shared boolean NOT NULL DEFAULT false;

CREATE TABLE goal_members (
    goal_id bigint NOT NULL REFERENCES goals ON DELETE CASCADE,
    account_id bigint NOT NULL REFERENCES accounts ON DELETE CASCADE,
    PRIMARY KEY (goal_id, account_id)
);

CREATE VIEW accessible_goals AS
    SELECT id AS goal_id, account_id FROM goals
    UNION ALL SELECT goal_id, account_id FROM goal_members;

ALTER TABLE goal_targets DROP CONSTRAINT goal_targets_pkey;
ALTER TABLE goal_targets ADD COLUMN account_id bigint REFERENCES accounts ON DELETE CASCADE;
UPDATE goal_targets t SET account_id = g.account_id FROM goals g WHERE g.id = t.goal_id;
ALTER TABLE goal_targets ALTER COLUMN account_id SET NOT NULL;
ALTER TABLE goal_targets ADD PRIMARY KEY (goal_id, account_id, week_start);

ALTER TABLE tasks ADD COLUMN assignee_id bigint REFERENCES accounts ON DELETE SET NULL;
UPDATE tasks SET assignee_id = account_id;
ALTER TABLE tasks DROP CONSTRAINT tasks_account_id_goal_id_fkey;
ALTER TABLE tasks ADD FOREIGN KEY (goal_id) REFERENCES goals;
DROP INDEX tasks_plan_idx;
CREATE INDEX tasks_plan_idx ON tasks (assignee_id, planned_date, position);
CREATE INDEX tasks_goal_idx ON tasks (goal_id);

ALTER TABLE time_entries DROP CONSTRAINT time_entries_account_id_task_id_fkey;
ALTER TABLE time_entries DROP CONSTRAINT time_entries_account_id_goal_id_fkey;
ALTER TABLE time_entries ADD FOREIGN KEY (task_id) REFERENCES tasks;
ALTER TABLE time_entries ADD FOREIGN KEY (goal_id) REFERENCES goals;
CREATE INDEX time_entries_goal_idx ON time_entries (goal_id, started_at);
