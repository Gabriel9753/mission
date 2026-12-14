package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

func (s Planner) CarryTasks(ctx context.Context, account int64, day time.Time) ([]Task, error) {
	rows, err := s.DB.Query(ctx, "SELECT "+taskFields+`
		FROM tasks WHERE assignee_id = $1 AND planned_date < $2 AND deleted_at IS NULL AND archived_at IS NULL
		AND ((completed_at IS NULL AND series_id IS NULL) OR completed_at >= $3::timestamptz)
		ORDER BY planned_date DESC, position, id`, account, day, day)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Task])
}

func (s Planner) DeleteGoal(ctx context.Context, account, id int64) error {
	return s.write(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `UPDATE goals SET deleted_at = COALESCE(deleted_at, now())
			WHERE id = $1 AND account_id = $2 RETURNING id`, id, account).Scan(&id); err != nil {
			return err
		}
		// Time entries retain their original goal. Assigned work stays with its assignee.
		if _, err := tx.Exec(ctx, `UPDATE tasks SET goal_id = NULL, account_id = COALESCE(assignee_id, account_id),
			deleted_at = CASE WHEN assignee_id IS NULL THEN COALESCE(deleted_at, now()) ELSE deleted_at END
			WHERE goal_id = $1`, id); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "UPDATE task_series SET goal_id = NULL WHERE goal_id = $1 AND account_id = $2", id, account)
		return err
	})
}

func (s Planner) ArchiveTask(ctx context.Context, account, id int64, archived bool) error {
	return s.write(ctx, func(tx pgx.Tx) error {
		result, err := tx.Exec(ctx, `UPDATE tasks
			SET archived_at = CASE WHEN $3 THEN COALESCE(archived_at, now()) ELSE NULL END,
			series_exception = series_exception OR series_id IS NOT NULL
			WHERE id = $1 AND assignee_id = $2 AND NOT activity AND deleted_at IS NULL`, id, account, archived)
		if err != nil {
			return err
		}
		if result.RowsAffected() == 0 {
			return pgx.ErrNoRows
		}
		if !archived {
			return nil
		}
		_, err = tx.Exec(ctx, `UPDATE time_entries SET ended_at = GREATEST(clock_timestamp(), started_at + interval '1 microsecond')
			WHERE task_id = $1 AND account_id = $2 AND ended_at IS NULL`, id, account)
		return err
	})
}

func (s Planner) SaveTaskNotes(ctx context.Context, account, id int64, notes string) error {
	return s.write(ctx, func(tx pgx.Tx) error {
		result, err := tx.Exec(ctx, `UPDATE tasks SET notes = $3, series_exception = series_exception OR series_id IS NOT NULL
			WHERE id = $1 AND assignee_id = $2 AND deleted_at IS NULL AND archived_at IS NULL`, id, account, notes)
		if err == nil && result.RowsAffected() == 0 {
			return pgx.ErrNoRows
		}
		return err
	})
}

type TaskSuggestion struct {
	Title string `json:"title"`
	Count int    `json:"count"`
}

func (s Planner) TaskSuggestions(ctx context.Context, account int64) ([]TaskSuggestion, error) {
	rows, err := s.DB.Query(ctx, `SELECT (array_agg(title ORDER BY id DESC))[1], count(*)::int
		FROM tasks WHERE assignee_id = $1 AND NOT activity AND deleted_at IS NULL
		GROUP BY lower(title) ORDER BY count(*) DESC, max(id) DESC LIMIT 4000`, account)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[TaskSuggestion])
}

type ArchiveItem struct {
	ID           int64     `json:"id"`
	Kind         string    `json:"kind"`
	Title        string    `json:"title"`
	Details      string    `json:"details"`
	Status       string    `json:"status"`
	At           time.Time `json:"at"`
	Color        string    `json:"color"`
	CanEdit      bool      `json:"canEdit"`
	CollectionID *int64    `json:"collectionId"`
}

func (s Planner) History(ctx context.Context, account int64, query, kind string, offset int) ([]ArchiveItem, error) {
	rows, err := s.DB.Query(ctx, `WITH history AS (
		SELECT id, 'task' AS kind, title, notes AS details,
			CASE WHEN archived_at IS NULL THEN 'completed' ELSE 'archived' END AS status,
			COALESCE(archived_at, completed_at) AS at, COALESCE((SELECT color FROM goals WHERE id = t.goal_id), '') AS color,
			true AS can_edit, NULL::bigint AS collection_id
		FROM tasks t WHERE assignee_id = $1 AND deleted_at IS NULL AND (completed_at IS NOT NULL OR archived_at IS NOT NULL)
		UNION ALL
		SELECT g.id, 'goal', g.title, '', 'completed', g.archived_at, g.color, true, NULL FROM goals g
		JOIN accessible_goals a ON a.goal_id = g.id WHERE a.account_id = $1 AND g.archived_at IS NOT NULL AND g.deleted_at IS NULL
		UNION ALL
		SELECT i.id, 'idea', d.title, d.details, 'archived', COALESCE(i.archived_at, i.expires_at), '', access.can_edit,i.collection_id
		FROM ideas i JOIN mission_search_documents d ON d.account_id=i.account_id AND d.kind='idea' AND d.ref=i.id::text
		JOIN accessible_ideas access ON access.idea_id=i.id WHERE access.account_id=$1 AND NOT `+activeIdea+`
	)
	SELECT * FROM history WHERE ($2 = '' OR strpos(lower(title || ' ' || details), lower($2)) > 0) AND ($3 = '' OR kind = $3)
	ORDER BY at DESC, kind, id DESC LIMIT 41 OFFSET $4`, account, query, kind, offset)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[ArchiveItem])
}
