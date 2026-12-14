package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

type DataGoal struct {
	ID        int64        `json:"id"`
	Title     string       `json:"title"`
	Color     string       `json:"color"`
	Archived  *time.Time   `json:"archived"`
	Deleted   *time.Time   `json:"deleted,omitempty"`
	Targets   []DataTarget `json:"targets"`
	CreatedAt *time.Time   `json:"createdAt,omitempty"`
}

type DataTarget struct {
	Week    string `json:"week"`
	Minutes int    `json:"minutes"`
}

type DataSeries struct {
	ID     int64   `json:"id"`
	Title  string  `json:"title"`
	Notes  string  `json:"notes"`
	GoalID *int64  `json:"goalId"`
	Start  string  `json:"start"`
	Color  *string `json:"color"`
	Rule
}

type DataTask struct {
	Task
	Deleted   *time.Time      `json:"deleted"`
	Exception bool            `json:"exception"`
	Checklist []ChecklistStep `json:"checklist,omitempty"`
}

type DataEntry struct {
	Note   string    `json:"note"`
	TaskID int64     `json:"taskId"`
	GoalID *int64    `json:"goalId"`
	Start  time.Time `json:"start"`
	End    time.Time `json:"end"`
}

type DataReview struct {
	Week string `json:"week"`
	Reflection
}

type DataCollection struct {
	ID          int64      `json:"id"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
	Pinned      bool       `json:"pinned"`
	Archived    *time.Time `json:"archived"`
}

type WorkspaceData struct {
	Version     int              `json:"version"`
	Goals       []DataGoal       `json:"goals"`
	Series      []DataSeries     `json:"series"`
	Tasks       []DataTask       `json:"tasks"`
	Entries     []DataEntry      `json:"entries"`
	Reviews     []DataReview     `json:"reviews"`
	Ideas       []DataIdea       `json:"ideas"`
	Collections []DataCollection `json:"collections,omitempty"`
}

type DataIdea struct {
	Idea
	Archived    *time.Time   `json:"archived"`
	Attachments []IdeaUpload `json:"attachments,omitempty"`
}

type ImportResult struct {
	Tasks        int  `json:"tasks"`
	Goals        int  `json:"goals"`
	Entries      int  `json:"entries"`
	SkippedTimes int  `json:"skippedTimes"`
	Duplicate    bool `json:"duplicate"`
}

var ErrInvalidData = errors.New("invalid workspace data")

func (s Planner) ExportWorkspace(ctx context.Context, account int64, attachments bool) (json.RawMessage, error) {
	var data []byte
	err := s.DB.QueryRow(ctx, `
		WITH personal AS (SELECT id FROM goals WHERE account_id = $1 AND NOT shared),
		owned AS (
			SELECT * FROM tasks t WHERE account_id = $1
		  	AND (t.goal_id IS NULL OR t.goal_id IN (SELECT id FROM personal))
		  	AND (t.deleted_at IS NULL OR t.series_id IS NOT NULL OR EXISTS (SELECT 1 FROM time_entries WHERE task_id = t.id AND account_id = $1))
		)
		SELECT jsonb_build_object('version', 1,
			'goals', COALESCE((SELECT jsonb_agg(jsonb_build_object('id', g.id, 'title', title, 'color', color,
				'archived', archived_at, 'deleted', deleted_at, 'createdAt', created_at,
				'targets', COALESCE((SELECT jsonb_agg(jsonb_build_object('week', week_start, 'minutes', minutes) ORDER BY week_start)
				FROM goal_targets WHERE goal_id = g.id AND account_id = $1), '[]'::jsonb)) ORDER BY g.id)
				FROM goals g WHERE g.id IN (SELECT id FROM personal)), '[]'::jsonb),
			'series', COALESCE((SELECT jsonb_agg(jsonb_build_object('id', id, 'title', title, 'notes', notes,
				'goalId', goal_id, 'start', start_date, 'end', end_date, 'frequency', frequency, 'every', repeat_every, 'weekdays', weekdays,
				'color', color, 'monthAtEnd', month_at_end, 'shortMonths', short_months, 'skipDates', skip_dates) ORDER BY id)
				FROM task_series WHERE account_id = $1), '[]'::jsonb),
			'tasks', COALESCE((SELECT jsonb_agg(jsonb_build_object('id', id, 'title', title, 'notes', notes, 'day', planned_date, 'activity', activity,
				'goalId', goal_id, 'completedAt', completed_at, 'seriesId', series_id, 'seriesDay', series_day,
				'deleted', deleted_at, 'archivedAt', archived_at, 'createdAt', created_at, 'color', color, 'exception', series_exception,
				'checklist', COALESCE((SELECT jsonb_agg(jsonb_build_object('title', c.title, 'done', c.done) ORDER BY c.id)
					FROM task_checklist_steps c WHERE c.task_id=owned.id), '[]'::jsonb)) ORDER BY planned_date, position, id) FROM owned), '[]'::jsonb),
			'entries', COALESCE((SELECT jsonb_agg(jsonb_build_object('taskId', task_id, 'goalId', goal_id,
				'note', note, 'start', started_at, 'end', ended_at) ORDER BY id) FROM time_entries WHERE account_id = $1
				AND ended_at IS NOT NULL AND task_id IN (SELECT id FROM owned)
				AND (goal_id IS NULL OR goal_id IN (SELECT id FROM personal))), '[]'::jsonb),
			'reviews', COALESCE((SELECT jsonb_agg(jsonb_build_object('week', week_start, 'wins', wins,
				'obstacles', obstacles, 'nextSteps', next_steps) ORDER BY week_start)
				FROM weekly_reviews WHERE account_id = $1), '[]'::jsonb),
			'collections', COALESCE((SELECT jsonb_agg(jsonb_build_object('id', id, 'title', title, 'description', description,
				'createdAt', created_at, 'updatedAt', updated_at, 'pinned', pinned, 'archived', archived_at) ORDER BY id)
				FROM idea_collections WHERE account_id = $1), '[]'::jsonb),
			'ideas', COALESCE((SELECT jsonb_agg(jsonb_build_object('id', id, 'title', title, 'body', body, 'createdAt', created_at,
				'updatedAt', updated_at, 'summary', summary, 'collectionId', collection_id,
				'expiresAt', expires_at, 'pinned', pinned, 'completed', completed, 'archived', archived_at,
				'notes', COALESCE((SELECT jsonb_agg(jsonb_build_object('body',n.body,'createdAt',n.created_at) ORDER BY n.id)
					FROM idea_notes n WHERE n.idea_id=ideas.id), '[]'::jsonb),
				'attachments', CASE WHEN $2::boolean THEN COALESCE((SELECT jsonb_agg(jsonb_build_object('name', f.name, 'mime', f.mime,
					'inlineKey', COALESCE(f.inline_key::text,''), 'data', translate(encode(f.data,'base64'),chr(10),'')) ORDER BY f.id) FROM idea_files f WHERE f.idea_id=ideas.id),'[]'::jsonb)
					ELSE '[]'::jsonb END,
				'taskId', (SELECT id FROM owned WHERE id = ideas.task_id)) ORDER BY id)
				FROM ideas WHERE (account_id=$1 AND collection_id IS NULL) OR collection_id IN (
					SELECT id FROM idea_collections WHERE account_id=$1
				)), '[]'::jsonb))`, account, attachments).Scan(&data)
	return json.RawMessage(data), err
}

func reference(ids map[int64]int64, old *int64) (*int64, error) {
	if old == nil {
		return nil, nil
	}
	if id := ids[*old]; id != 0 {
		return &id, nil
	}
	return nil, ErrInvalidData
}

func (s Planner) ImportWorkspace(ctx context.Context, account int64, data WorkspaceData, digest []byte) (ImportResult, error) {
	var result ImportResult
	err := s.write(ctx, func(tx pgx.Tx) error {
		receipt, err := tx.Exec(ctx, "INSERT INTO workspace_imports VALUES ($1, $2) ON CONFLICT DO NOTHING", account, digest)
		if err != nil {
			return err
		}
		if receipt.RowsAffected() == 0 {
			result.Duplicate = true
			return nil
		}
		goals := make(map[int64]int64, len(data.Goals))
		series := make(map[int64]int64, len(data.Series))
		tasks := make(map[int64]int64, len(data.Tasks))
		for _, goal := range data.Goals {
			if goal.ID < 1 || goals[goal.ID] != 0 {
				return ErrInvalidData
			}
			var id int64
			if err := tx.QueryRow(ctx, `INSERT INTO goals (account_id, title, color, archived_at, deleted_at, created_at)
				VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`, account, goal.Title, goal.Color, goal.Archived, goal.Deleted, goal.CreatedAt).Scan(&id); err != nil {
				return err
			}
			goals[goal.ID] = id
			for _, target := range goal.Targets {
				week, err := time.Parse(time.DateOnly, target.Week)
				if err != nil {
					return ErrInvalidData
				}
				if err := saveTarget(ctx, tx, account, id, week, target.Minutes); err != nil {
					return err
				}
			}
			result.Goals++
		}
		for _, item := range data.Series {
			if item.ID < 1 || series[item.ID] != 0 {
				return ErrInvalidData
			}
			goal, err := reference(goals, item.GoalID)
			if err != nil {
				return err
			}
			if item.Weekdays == nil {
				item.Weekdays = []int16{}
			}
			var id int64
			if err := tx.QueryRow(ctx, `INSERT INTO task_series
				(account_id,title,notes,goal_id,start_date,end_date,frequency,repeat_every,weekdays,color,month_at_end,short_months,skip_dates)
				VALUES ($1,$2,$3,$4,$5::text::date,$6::text::date,$7,$8,$9,$10,$11,$12,COALESCE($13::text[]::date[], '{}')) RETURNING id`,
				account, item.Title, item.Notes, goal, item.Start, item.End, item.Frequency, item.Every, item.Weekdays,
				item.Color, item.MonthAtEnd, item.ShortMonths, item.SkipDates).Scan(&id); err != nil {
				return err
			}
			series[item.ID] = id
		}
		for _, task := range data.Tasks {
			if task.ID < 1 || tasks[task.ID] != 0 {
				return ErrInvalidData
			}
			goal, err := reference(goals, task.GoalID)
			if err != nil {
				return err
			}
			rule, err := reference(series, task.SeriesID)
			if err != nil {
				return err
			}
			var id int64
			if err := tx.QueryRow(ctx, `INSERT INTO tasks
				(account_id,assignee_id,title,notes,goal_id,planned_date,position,completed_at,series_id,series_day,series_exception,deleted_at,color,archived_at,created_at,activity)
				VALUES ($1,$1,$2,$3,$4,$5::text::date,
				(SELECT COALESCE(max(position),0)+1 FROM tasks WHERE assignee_id=$1 AND planned_date IS NOT DISTINCT FROM $5::text::date),
				$6,$7,$8::text::date,$9,$10,$11,$12,$13,$14) RETURNING id`, account, task.Title, task.Notes, goal, task.Day,
				task.CompletedAt, rule, task.SeriesDay, task.Exception || task.Deleted != nil || task.ArchivedAt != nil,
				task.Deleted, task.Color, task.ArchivedAt, task.CreatedAt, task.Activity).Scan(&id); err != nil {
				return err
			}
			tasks[task.ID] = id
			if len(task.Checklist) > 0 {
				titles := make([]string, len(task.Checklist))
				done := make([]bool, len(task.Checklist))
				for i, step := range task.Checklist {
					titles[i], done[i] = step.Title, step.Done
				}
				if _, err := tx.Exec(ctx, `INSERT INTO task_checklist_steps (task_id,title,done)
					SELECT $1,title,done FROM unnest($2::text[], $3::boolean[]) WITH ORDINALITY AS steps(title,done,position)
					ORDER BY position`, id, titles, done); err != nil {
					return err
				}
			}
			if task.Deleted == nil {
				result.Tasks++
			}
		}
		for _, entry := range data.Entries {
			task := tasks[entry.TaskID]
			goal, err := reference(goals, entry.GoalID)
			if err != nil || task == 0 || entry.Start.IsZero() || !entry.End.After(entry.Start) || entry.Start.After(time.Now()) {
				return ErrInvalidData
			}
			inserted, err := tx.Exec(ctx, `INSERT INTO time_entries (account_id,task_id,goal_id,started_at,ended_at,note)
				SELECT $1,$2,$3,$4,$5,$6 WHERE NOT EXISTS (
					SELECT 1 FROM time_entries WHERE account_id=$1 AND started_at<$5 AND (ended_at IS NULL OR ended_at>$4)
				)`, account, task, goal, entry.Start, entry.End, entry.Note)
			if err != nil {
				return err
			}
			if inserted.RowsAffected() == 0 {
				result.SkippedTimes++
			} else {
				result.Entries++
			}
		}
		for _, review := range data.Reviews {
			if _, err := tx.Exec(ctx, `INSERT INTO weekly_reviews (account_id,week_start,wins,obstacles,next_steps)
				VALUES ($1,$2::text::date,$3,$4,$5) ON CONFLICT DO NOTHING`,
				account, review.Week, review.Wins, review.Obstacles, review.NextSteps); err != nil {
				return err
			}
		}
		collections := make(map[int64]int64, len(data.Collections))
		for _, collection := range data.Collections {
			if collection.ID < 1 || collections[collection.ID] != 0 {
				return ErrInvalidData
			}
			var id int64
			if err := tx.QueryRow(ctx, `INSERT INTO idea_collections (account_id,title,description,created_at,updated_at,pinned,archived_at)
				VALUES ($1,$2,$3,$4,GREATEST($4::timestamptz,$5::timestamptz),$6,$7) RETURNING id`, account, collection.Title, collection.Description,
				collection.CreatedAt, collection.UpdatedAt, collection.Pinned, collection.Archived).Scan(&id); err != nil {
				return err
			}
			collections[collection.ID] = id
		}
		for _, idea := range data.Ideas {
			task, err := reference(tasks, idea.TaskID)
			if err != nil {
				return err
			}
			collection, err := reference(collections, idea.CollectionID)
			if err != nil {
				return err
			}
			var id int64
			updated := idea.UpdatedAt
			if updated.Before(idea.CreatedAt) {
				updated = idea.CreatedAt
			}
			if err := tx.QueryRow(ctx, `INSERT INTO ideas (account_id, body, created_at, expires_at, archived_at, pinned, completed, task_id, updated_at, summary, collection_id, title)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) RETURNING id`, account, idea.Body, idea.CreatedAt, idea.ExpiresAt,
				idea.Archived, idea.Pinned, idea.Completed, task, updated, idea.Summary, collection, idea.Title).Scan(&id); err != nil {
				return err
			}
			if err := insertIdeaFiles(ctx, tx, id, idea.Attachments); err != nil {
				return err
			}
			if err := updateIdeaLinks(ctx, tx, id, idea.Body); err != nil {
				return err
			}
			for _, note := range idea.Notes {
				if _, err := tx.Exec(ctx, "INSERT INTO idea_notes (idea_id,body,created_at) VALUES ($1,$2,$3)", id, note.Body, note.CreatedAt); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return ImportResult{}, fmt.Errorf("import workspace: %w", err)
	}
	return result, nil
}

func (s Planner) ClearPersonalTasks(ctx context.Context, account int64) (int64, error) {
	var count int64
	err := s.write(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "UPDATE task_series SET end_date = start_date - 1 WHERE account_id = $1", account); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, `WITH removed AS (
			UPDATE tasks t SET deleted_at = clock_timestamp(), series_exception = series_id IS NOT NULL
			WHERE t.assignee_id = $1 AND NOT t.activity AND t.deleted_at IS NULL
			  AND NOT EXISTS (SELECT 1 FROM goals g WHERE g.id = t.goal_id AND g.shared)
			RETURNING id
		), stopped AS (
			UPDATE time_entries SET ended_at = GREATEST(clock_timestamp(), started_at + interval '1 microsecond')
			WHERE account_id = $1 AND ended_at IS NULL AND task_id IN (SELECT id FROM removed)
		) SELECT count(*) FROM removed`, account).Scan(&count)
		return err
	})
	return count, err
}
