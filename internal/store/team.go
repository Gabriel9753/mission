package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

type Member struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
}

type Contribution struct {
	Username string `json:"username"`
	Seconds  int64  `json:"seconds"`
}

type TeamTask struct {
	Task
	AssigneeID *int64 `json:"assigneeId"`
	CanDelete  bool   `json:"canDelete"`
}

type Team struct {
	Members       []Member       `json:"members"`
	Tasks         []TeamTask     `json:"tasks"`
	Contributions []Contribution `json:"contributions"`
}

func (s Planner) Team(ctx context.Context, account, goal int64, start, end time.Time) (Team, error) {
	var team Team
	err := pgx.BeginTxFunc(ctx, s.DB, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT true FROM accessible_goals a JOIN goals g ON g.id = a.goal_id
			WHERE a.account_id = $1 AND a.goal_id = $2 AND g.shared AND g.deleted_at IS NULL`, account, goal).Scan(&ok); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT a.id, a.username FROM accounts a JOIN accessible_goals access ON access.account_id = a.id
			WHERE access.goal_id = $1 ORDER BY a.username`, goal)
		if err != nil {
			return err
		}
		if team.Members, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Member]); err != nil {
			return err
		}
		rows, err = tx.Query(ctx, "SELECT "+taskFields+`, assignee_id,
			(assignee_id IS NOT DISTINCT FROM $2::bigint OR $2 = (SELECT account_id FROM goals WHERE id = $1))
			FROM tasks WHERE goal_id = $1 AND deleted_at IS NULL AND archived_at IS NULL
			ORDER BY (completed_at IS NOT NULL), planned_date NULLS FIRST, id`, goal, account)
		if err != nil {
			return err
		}
		team.Tasks, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (TeamTask, error) {
			var t TeamTask
			err := row.Scan(&t.Activity, &t.ID, &t.Title, &t.Notes, &t.GoalID, &t.Day, &t.CompletedAt, &t.SeriesID, &t.SeriesDay, &t.Color, &t.ArchivedAt, &t.CreatedAt, &t.AssigneeID, &t.CanDelete)
			return t, err
		})
		if err != nil {
			return err
		}
		rows, err = tx.Query(ctx, `SELECT a.username, SUM(floor(EXTRACT(EPOCH FROM
			LEAST(e.ended_at, $3::timestamptz) - GREATEST(e.started_at, $2::timestamptz))))::bigint
			FROM time_entries e JOIN accounts a ON a.id = e.account_id
			WHERE e.goal_id = $1 AND e.started_at < $3 AND e.ended_at > $2
			GROUP BY a.username ORDER BY a.username`, goal, start, end)
		if err != nil {
			return err
		}
		team.Contributions, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Contribution])
		return err
	})
	return team, err
}

func (s Planner) SetMember(ctx context.Context, account, goal int64, username string, remove bool) error {
	return s.write(ctx, func(tx pgx.Tx) error {
		var member int64
		err := tx.QueryRow(ctx, `SELECT a.id FROM goals g CROSS JOIN accounts a
			WHERE g.id = $1 AND g.account_id = $2 AND g.shared AND g.deleted_at IS NULL AND a.username = $3 AND a.id <> $2`,
			goal, account, username).Scan(&member)
		if err != nil {
			return err
		}
		if !remove {
			_, err = tx.Exec(ctx, "INSERT INTO goal_members (goal_id, account_id) VALUES ($1, $2) ON CONFLICT DO NOTHING", goal, member)
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM goal_members WHERE goal_id = $1 AND account_id = $2", goal, member); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `WITH affected AS (
			UPDATE tasks SET assignee_id = NULL WHERE goal_id = $1 AND assignee_id = $2 RETURNING id
		) UPDATE time_entries SET ended_at = GREATEST(clock_timestamp(), started_at + interval '1 microsecond')
		WHERE task_id IN (SELECT id FROM affected) AND ended_at IS NULL`, goal, member)
		return err
	})
}

func (s Planner) SaveTeamTask(ctx context.Context, member, goal int64, task TeamTask, day *time.Time) error {
	return s.write(ctx, func(tx pgx.Tx) error {
		var valid bool
		if err := tx.QueryRow(ctx, `SELECT true FROM accessible_goals a JOIN goals g ON g.id = a.goal_id
			WHERE a.account_id = $1 AND a.goal_id = $2 AND g.shared AND g.archived_at IS NULL AND g.deleted_at IS NULL`, member, goal).Scan(&valid); err != nil {
			return err
		}
		if task.AssigneeID != nil {
			if err := tx.QueryRow(ctx, "SELECT true FROM accessible_goals WHERE account_id = $1 AND goal_id = $2",
				*task.AssigneeID, goal).Scan(&valid); err != nil {
				return err
			}
		}
		const position = "(SELECT COALESCE(max(position), 0) + 1 FROM tasks WHERE assignee_id = $4 AND planned_date IS NOT DISTINCT FROM $5::date)"
		if task.ID == 0 {
			_, err := tx.Exec(ctx, "INSERT INTO tasks (goal_id, title, notes, assignee_id, planned_date, position, account_id, color) "+
				"VALUES ($1, $2, $3, $4, $5, "+position+", $6, $7)", goal, task.Title, task.Notes, task.AssigneeID, day, member, task.Color)
			return err
		}
		var changed bool
		if err := tx.QueryRow(ctx, "SELECT assignee_id IS DISTINCT FROM $3::bigint FROM tasks WHERE goal_id = $1 AND id = $2 AND deleted_at IS NULL AND archived_at IS NULL",
			goal, task.ID, task.AssigneeID).Scan(&changed); err != nil {
			return err
		}
		if changed {
			if _, err := tx.Exec(ctx, `UPDATE time_entries SET ended_at = GREATEST(clock_timestamp(), started_at + interval '1 microsecond')
				WHERE task_id = $1 AND ended_at IS NULL`, task.ID); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `UPDATE tasks SET title = $2, notes = $3, color = $7,
			position = CASE WHEN assignee_id IS DISTINCT FROM $4::bigint OR planned_date IS DISTINCT FROM $5::date
				THEN `+position+` ELSE position END,
			assignee_id = $4, planned_date = $5 WHERE goal_id = $1 AND id = $6`,
			goal, task.Title, task.Notes, task.AssigneeID, day, task.ID, task.Color)
		return err
	})
}

func saveTarget(ctx context.Context, tx pgx.Tx, account, goal int64, week time.Time, minutes int) error {
	_, err := tx.Exec(ctx, `INSERT INTO goal_targets (goal_id, account_id, week_start, minutes) VALUES ($1, $2, $3, $4)
		ON CONFLICT (goal_id, account_id, week_start) DO UPDATE SET minutes = EXCLUDED.minutes`, goal, account, week, minutes)
	return err
}

func (s Planner) SetTarget(ctx context.Context, account, goal int64, week time.Time, minutes int) error {
	return s.write(ctx, func(tx pgx.Tx) error {
		var valid bool
		if err := tx.QueryRow(ctx, "SELECT true FROM accessible_goals a JOIN goals g ON g.id = a.goal_id WHERE a.account_id = $1 AND a.goal_id = $2 AND g.deleted_at IS NULL",
			account, goal).Scan(&valid); err != nil {
			return err
		}
		return saveTarget(ctx, tx, account, goal, week, minutes)
	})
}
