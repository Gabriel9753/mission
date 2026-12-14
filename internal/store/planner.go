package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrConflict = errors.New("planner state changed")
var ErrUnavailableGoal = errors.New("goal is unavailable")
var ErrOverlap = errors.New("time entry overlaps")

type Planner struct {
	DB *pgxpool.Pool
}

// Shared assignments, plan ordering and timers can affect multiple accounts.
func (s Planner) write(ctx context.Context, fn func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(704932820)"); err != nil {
			return err
		}
		return fn(tx)
	})
}

type Goal struct {
	ID            int64      `json:"id"`
	Title         string     `json:"title"`
	Color         string     `json:"color"`
	Archived      bool       `json:"archived"`
	TargetMinutes int        `json:"targetMinutes"`
	Shared        bool       `json:"shared"`
	Owner         bool       `json:"owner"`
	CreatedAt     *time.Time `json:"createdAt"`
	LastTaskAt    *time.Time `json:"lastTaskAt"`
	WeekSeconds   *int64     `json:"weekSeconds,omitempty"`
}

func (s Planner) Goals(ctx context.Context, account int64, week time.Time, withProgress bool) ([]Goal, error) {
	rows, err := s.DB.Query(ctx, `
		WITH worked AS (
			SELECT goal_id, SUM(floor(EXTRACT(EPOCH FROM LEAST(ended_at, $5::timestamptz) - GREATEST(started_at, $4::timestamptz))))::bigint AS seconds
			FROM time_entries WHERE $3::boolean AND account_id = $1 AND goal_id IS NOT NULL
				AND started_at < $5 AND ended_at > $4 GROUP BY goal_id
		)
		SELECT g.id, g.title, g.color, g.archived_at IS NOT NULL,
		       COALESCE((SELECT minutes FROM goal_targets WHERE goal_id = g.id AND account_id = $1 AND week_start <= $2
		                 ORDER BY week_start DESC LIMIT 1), 0), g.shared, g.account_id = $1, g.created_at,
		       (SELECT max(t.created_at) FROM tasks t WHERE t.goal_id = g.id AND t.assignee_id = $1 AND t.deleted_at IS NULL),
		       CASE WHEN $3 THEN COALESCE(w.seconds, 0) END
		FROM goals g JOIN accessible_goals a ON a.goal_id = g.id LEFT JOIN worked w ON w.goal_id = g.id
		WHERE a.account_id = $1 AND g.deleted_at IS NULL ORDER BY g.archived_at NULLS FIRST, g.id
	`, account, week, withProgress, week, week.AddDate(0, 0, 7))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Goal])
}

func (s Planner) SaveGoal(ctx context.Context, account int64, goal Goal, week time.Time) (int64, error) {
	err := s.write(ctx, func(tx pgx.Tx) error {
		if goal.ID == 0 {
			if err := tx.QueryRow(ctx, "INSERT INTO goals (account_id, title, color, shared) VALUES ($1, $2, $3, $4) RETURNING id",
				account, goal.Title, goal.Color, goal.Shared).Scan(&goal.ID); err != nil {
				return err
			}
		} else {
			result, err := tx.Exec(ctx, `UPDATE goals SET title = $3, color = $4,
				archived_at = CASE WHEN $5 THEN COALESCE(archived_at, now()) ELSE NULL END
				WHERE account_id = $1 AND id = $2 AND deleted_at IS NULL`, account, goal.ID, goal.Title, goal.Color, goal.Archived)
			if err != nil {
				return err
			}
			if result.RowsAffected() == 0 {
				return pgx.ErrNoRows
			}
		}
		return saveTarget(ctx, tx, account, goal.ID, week, goal.TargetMinutes)
	})
	return goal.ID, err
}

type Task struct {
	Activity    bool       `json:"activity"`
	ID          int64      `json:"id"`
	Title       string     `json:"title"`
	Notes       string     `json:"notes"`
	GoalID      *int64     `json:"goalId"`
	Day         *string    `json:"day"`
	CompletedAt *time.Time `json:"completedAt"`
	SeriesID    *int64     `json:"seriesId"`
	SeriesDay   *string    `json:"seriesDay"`
	Color       *string    `json:"color"`
	ArchivedAt  *time.Time `json:"archivedAt"`
	CreatedAt   *time.Time `json:"createdAt"`
}

const taskFields = "activity, id, title, notes, goal_id, to_char(planned_date, 'YYYY-MM-DD'), completed_at, series_id, to_char(series_day, 'YYYY-MM-DD'), color, archived_at, created_at"

func (s Planner) Tasks(ctx context.Context, account int64, start, end *time.Time, all bool) ([]Task, error) {
	rows, err := s.DB.Query(ctx, `SELECT activity, id, title, CASE WHEN assignee_id = $1 THEN notes ELSE '' END, goal_id,
		CASE WHEN assignee_id = $1 THEN to_char(planned_date, 'YYYY-MM-DD') END,
		CASE WHEN assignee_id = $1 THEN completed_at END, series_id, to_char(series_day, 'YYYY-MM-DD'), color, archived_at, created_at
		FROM tasks WHERE NOT activity AND deleted_at IS NULL AND ($4 OR archived_at IS NULL) AND (assignee_id = $1 OR
		($4 AND EXISTS (SELECT 1 FROM time_entries e WHERE e.account_id = $1 AND e.task_id = tasks.id)))
		AND ($4 OR CASE WHEN $2::date IS NULL THEN planned_date IS NULL
		              ELSE planned_date >= $2 AND planned_date < $3 END)
		ORDER BY planned_date NULLS FIRST, (completed_at IS NOT NULL), position, id`, account, start, end, all)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Task])
}

type TaskOption struct {
	ID        int64       `json:"id"`
	Title     string      `json:"title"`
	Day       *string     `json:"day"`
	GoalID    *int64      `json:"goalId"`
	Activity  bool        `json:"activity"`
	Open      bool        `json:"open"`
	Focusable bool        `json:"focusable"`
	Count     int         `json:"count"`
	Recent    []time.Time `json:"recent"`
}

func (s Planner) TaskOptions(ctx context.Context, account int64, day time.Time) ([]TaskOption, error) {
	rows, err := s.DB.Query(ctx, `SELECT t.id,t.title,to_char(t.planned_date,'YYYY-MM-DD'),t.goal_id,t.activity,
		t.completed_at IS NULL AND t.archived_at IS NULL,
		t.completed_at IS NULL AND t.archived_at IS NULL AND (t.activity OR
			t.planned_date IS NOT NULL AND (t.planned_date=$2 OR t.planned_date<$2 AND t.series_id IS NULL)),
		CASE WHEN activity THEN (SELECT count(*) FROM time_entries WHERE account_id=$1 AND task_id=t.id) ELSE 0 END,
		ARRAY(SELECT started_at FROM time_entries WHERE account_id=$1 AND task_id=t.id AND t.activity ORDER BY started_at DESC LIMIT 100)
		FROM tasks t WHERE t.assignee_id=$1 AND t.deleted_at IS NULL ORDER BY title,id`, account, day)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[TaskOption])
}

func (s Planner) AssignGoal(ctx context.Context, account, task, goal int64) error {
	return s.write(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `UPDATE tasks SET goal_id=$3, series_exception=series_id IS NOT NULL
			WHERE assignee_id=$1 AND id=$2 AND goal_id IS NULL AND completed_at IS NULL AND archived_at IS NULL AND deleted_at IS NULL
			AND EXISTS(SELECT 1 FROM goals WHERE account_id=$1 AND id=$3 AND NOT shared AND archived_at IS NULL AND deleted_at IS NULL)
			RETURNING id`, account, task, goal).Scan(&task)
	})
}

func (s Planner) GoalTasks(ctx context.Context, account, goal int64) ([]Task, error) {
	rows, err := s.DB.Query(ctx, "SELECT "+taskFields+`
		FROM tasks WHERE assignee_id = $1 AND goal_id = $2 AND deleted_at IS NULL AND archived_at IS NULL
		ORDER BY (completed_at IS NOT NULL), planned_date NULLS FIRST, position, id`, account, goal)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Task])
}

const nextTaskPosition = "(SELECT COALESCE(max(position), 0) + 1 FROM tasks WHERE assignee_id = $1 AND planned_date IS NOT DISTINCT FROM $5::date AND archived_at IS NULL AND deleted_at IS NULL)"

func insertTask(ctx context.Context, tx pgx.Tx, account int64, task Task, day *time.Time, atTop bool) (int64, error) {
	err := tx.QueryRow(ctx, `INSERT INTO tasks (account_id, assignee_id, title, notes, goal_id, planned_date, color, activity, position)
		VALUES ($1, $1, $2, $3, $4, $5, $6, $8, CASE WHEN $7::boolean THEN
			(SELECT COALESCE(min(position), 1) - 1 FROM tasks WHERE assignee_id = $1
			AND planned_date IS NOT DISTINCT FROM $5::date AND archived_at IS NULL AND deleted_at IS NULL AND completed_at IS NULL)
			ELSE `+nextTaskPosition+` END) RETURNING id`,
		account, task.Title, task.Notes, task.GoalID, day, task.Color, atTop, task.Activity).Scan(&task.ID)
	return task.ID, err
}

func (s Planner) SaveTask(ctx context.Context, account int64, task Task, day *time.Time, atTop bool) (int64, error) {
	err := s.write(ctx, func(tx pgx.Tx) error {
		var previousGoal *int64
		var shared bool
		if task.ID != 0 {
			if err := tx.QueryRow(ctx, `SELECT goal_id, COALESCE((SELECT shared FROM goals WHERE id = goal_id), false)
				FROM tasks WHERE assignee_id = $1 AND id = $2 AND activity=$3 AND deleted_at IS NULL`, account, task.ID, task.Activity).Scan(&previousGoal, &shared); err != nil {
				return err
			}
		}
		if shared && (task.GoalID == nil || *task.GoalID != *previousGoal) {
			return ErrUnavailableGoal
		}
		if task.GoalID != nil && (previousGoal == nil || *task.GoalID != *previousGoal) {
			var valid bool
			if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM goals WHERE account_id = $1 AND id = $2 AND deleted_at IS NULL AND archived_at IS NULL AND NOT shared)",
				account, task.GoalID).Scan(&valid); err != nil {
				return err
			}
			if !valid {
				return ErrUnavailableGoal
			}
		}
		if task.ID == 0 {
			var err error
			task.ID, err = insertTask(ctx, tx, account, task, day, atTop)
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE tasks SET title = $2, notes = $3, goal_id = $4, color = $7,
			position = CASE WHEN planned_date IS DISTINCT FROM $5::date THEN `+nextTaskPosition+` ELSE position END,
			planned_date = $5, series_exception = series_id IS NOT NULL WHERE assignee_id = $1 AND id = $6`,
			account, task.Title, task.Notes, task.GoalID, day, task.ID, task.Color)
		return err
	})
	return task.ID, err
}

func (s Planner) MoveTask(ctx context.Context, account, id int64, day *time.Time, before *int64) error {
	return s.write(ctx, func(tx pgx.Tx) error {
		var completed bool
		err := tx.QueryRow(ctx, `SELECT completed_at IS NOT NULL
			FROM tasks WHERE assignee_id = $1 AND id = $2 AND NOT activity AND deleted_at IS NULL AND archived_at IS NULL`, account, id).Scan(&completed)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT id FROM tasks WHERE assignee_id = $1 AND id <> $2 AND NOT activity AND deleted_at IS NULL AND archived_at IS NULL
			AND planned_date IS NOT DISTINCT FROM $3::date AND (completed_at IS NOT NULL) = $4
			ORDER BY position, id`, account, id, day, completed)
		if err != nil {
			return err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
		if err != nil {
			return err
		}
		index := len(ids)
		if before != nil {
			found := false
			for i, other := range ids {
				if other == *before {
					index, found = i, true
					break
				}
			}
			if !found {
				return ErrConflict
			}
		}
		ids = append(ids, 0)
		copy(ids[index+1:], ids[index:])
		ids[index] = id
		_, err = tx.Exec(ctx, `UPDATE tasks AS t SET planned_date = $2, position = ordered.position,
			series_exception = t.series_exception OR (t.id = $4 AND t.series_id IS NOT NULL AND t.planned_date IS DISTINCT FROM $2::date)
			FROM unnest($3::bigint[]) WITH ORDINALITY AS ordered(id, position)
			WHERE t.assignee_id = $1 AND t.id = ordered.id`, account, day, ids, id)
		return err
	})
}

func (s Planner) CompleteTask(ctx context.Context, account, id int64, complete bool) error {
	return s.write(ctx, func(tx pgx.Tx) error {
		result, err := tx.Exec(ctx, `UPDATE tasks SET series_exception = series_id IS NOT NULL, completed_at =
			CASE WHEN $3 THEN COALESCE(completed_at, now()) ELSE NULL END
			WHERE assignee_id = $1 AND id = $2 AND NOT activity AND deleted_at IS NULL`, account, id, complete)
		if err != nil {
			return err
		}
		if result.RowsAffected() == 0 {
			return pgx.ErrNoRows
		}
		if complete {
			if err := pauseTaskTimer(ctx, tx, account, id); err != nil {
				return err
			}
			return settlePomodoro(ctx, tx, account, id, "", true, nil)
		}
		return nil
	})
}

func (s Planner) DeleteTask(ctx context.Context, account, id int64) error {
	return s.write(ctx, func(tx pgx.Tx) error {
		// Keep the row for historical time entries and to suppress skipped series occurrences.
		result, err := tx.Exec(ctx, `UPDATE tasks t
			SET deleted_at = COALESCE(deleted_at, clock_timestamp()), series_exception = series_id IS NOT NULL
			WHERE t.id = $2 AND (t.assignee_id = $1 OR EXISTS (
				SELECT 1 FROM goals g WHERE g.id = t.goal_id AND g.shared AND g.account_id = $1
			))`, account, id)
		if err != nil {
			return err
		}
		if result.RowsAffected() == 0 {
			return pgx.ErrNoRows
		}
		_, err = tx.Exec(ctx, `UPDATE time_entries SET ended_at = GREATEST(clock_timestamp(), started_at + interval '1 microsecond')
			WHERE task_id = $1 AND ended_at IS NULL`, id)
		return err
	})
}
