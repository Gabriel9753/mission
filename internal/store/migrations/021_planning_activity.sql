CREATE TABLE planning_activity (
    happened_at timestamptz NOT NULL,
    idea_id bigint REFERENCES ideas ON DELETE CASCADE,
    goal_id bigint REFERENCES goals ON DELETE CASCADE,
    account_id bigint REFERENCES accounts ON DELETE CASCADE,
    created boolean NOT NULL,
    CHECK (num_nonnulls(idea_id, goal_id) = 1 AND (account_id IS NULL OR goal_id IS NOT NULL))
);

CREATE INDEX planning_activity_time_idx ON planning_activity (happened_at);
CREATE INDEX planning_activity_idea_idx ON planning_activity (idea_id) WHERE idea_id IS NOT NULL;
CREATE INDEX planning_activity_goal_idx ON planning_activity (goal_id) WHERE goal_id IS NOT NULL;
CREATE INDEX planning_activity_account_idx ON planning_activity (account_id) WHERE account_id IS NOT NULL;

INSERT INTO planning_activity (happened_at, idea_id, created)
    SELECT created_at, id, true FROM ideas
    UNION ALL SELECT updated_at, id, false FROM ideas WHERE updated_at <> created_at;
INSERT INTO planning_activity (happened_at, goal_id, created)
    SELECT created_at, id, true FROM goals WHERE created_at IS NOT NULL AND deleted_at IS NULL
    UNION ALL SELECT archived_at, id, false FROM goals WHERE archived_at IS NOT NULL AND deleted_at IS NULL;

CREATE FUNCTION record_planning_idea() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'INSERT' THEN
        INSERT INTO planning_activity (happened_at, idea_id, created) VALUES (NEW.created_at, NEW.id, true);
        IF NEW.updated_at <> NEW.created_at THEN
            INSERT INTO planning_activity (happened_at, idea_id, created) VALUES (NEW.updated_at, NEW.id, false);
        END IF;
    ELSIF NEW.updated_at IS DISTINCT FROM OLD.updated_at THEN
        INSERT INTO planning_activity (happened_at, idea_id, created) VALUES (NEW.updated_at, NEW.id, false);
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER record_idea_in_plan AFTER INSERT OR UPDATE OF updated_at ON ideas
    FOR EACH ROW EXECUTE FUNCTION record_planning_idea();

CREATE FUNCTION record_planning_goal() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_TABLE_NAME = 'goal_targets' THEN
        IF TG_OP = 'INSERT' OR NEW.minutes IS DISTINCT FROM OLD.minutes THEN
            INSERT INTO planning_activity (happened_at, goal_id, account_id, created) VALUES (now(), NEW.goal_id, NEW.account_id, false);
        END IF;
    ELSIF TG_OP = 'INSERT' THEN
        IF NEW.created_at IS NOT NULL THEN
            INSERT INTO planning_activity (happened_at, goal_id, created) VALUES (NEW.created_at, NEW.id, true);
        END IF;
    ELSIF (NEW.title, NEW.color, NEW.archived_at, NEW.shared) IS DISTINCT FROM (OLD.title, OLD.color, OLD.archived_at, OLD.shared) THEN
        INSERT INTO planning_activity (happened_at, goal_id, created) VALUES (now(), NEW.id, false);
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER record_goal_in_plan AFTER INSERT OR UPDATE OF title, color, archived_at, shared ON goals
    FOR EACH ROW EXECUTE FUNCTION record_planning_goal();
CREATE TRIGGER record_goal_target_in_plan AFTER INSERT OR UPDATE OF minutes ON goal_targets
    FOR EACH ROW EXECUTE FUNCTION record_planning_goal();
