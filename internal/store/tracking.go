package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

type Focus struct {
	Task           *Task      `json:"task"`
	GoalTitle      *string    `json:"goalTitle"`
	GoalColor      *string    `json:"goalColor"`
	EntryID        *int64     `json:"entryId"`
	StartedAt      *time.Time `json:"startedAt"`
	TrackedSeconds int64      `json:"trackedSeconds"`
	Now            time.Time  `json:"now"`
	GoalTarget     int        `json:"goalTarget"`
	GoalSeconds    int64      `json:"goalSeconds"`
	GoalRunning    bool       `json:"goalRunning"`
	WeekEndsAt     time.Time  `json:"weekEndsAt"`
	Pomodoro       *Pomodoro  `json:"pomodoro"`
}

func (s Planner) Focus(ctx context.Context, account int64, day time.Time, preferredTask int64, preferGoalOnly bool) (Focus, error) {
	var focus Focus
	var task Task
	week := day.AddDate(0, 0, -(int(day.Weekday())+6)%7)
	focus.WeekEndsAt = week.AddDate(0, 0, 7)
	err := s.DB.QueryRow(ctx, `
		WITH running AS (
			SELECT id, task_id, started_at, goal_id FROM time_entries WHERE account_id = $1 AND ended_at IS NULL
		), chosen AS (
			SELECT t.* FROM tasks t LEFT JOIN running r ON r.task_id = t.id
			WHERE t.assignee_id = $1 AND t.deleted_at IS NULL AND t.archived_at IS NULL AND
				(r.id IS NOT NULL OR (t.completed_at IS NULL AND (t.planned_date = $2 OR (t.planned_date < $2 AND t.series_id IS NULL))))
			ORDER BY (r.id IS NOT NULL) DESC, (t.id = $6 AND (NOT $7 OR t.goal_id IS NOT NULL)) DESC, (t.goal_id IS NOT NULL) DESC,
				t.planned_date DESC, t.position, t.id LIMIT 1
		)
		SELECT `+taskFields+`,
			(SELECT title FROM goals WHERE id = chosen.goal_id), (SELECT color FROM goals WHERE id = chosen.goal_id),
			(SELECT id FROM running), (SELECT started_at FROM running),
			COALESCE((SELECT floor(SUM(EXTRACT(EPOCH FROM e.ended_at - e.started_at)))::bigint
				FROM time_entries e WHERE e.account_id = $1 AND e.task_id = chosen.id AND e.ended_at IS NOT NULL), 0),
			statement_timestamp(),
			COALESCE((SELECT minutes FROM goal_targets WHERE account_id = $1 AND goal_id = chosen.goal_id
				AND week_start <= $3::date ORDER BY week_start DESC LIMIT 1), 0),
			COALESCE((SELECT floor(SUM(EXTRACT(EPOCH FROM LEAST(COALESCE(e.ended_at, statement_timestamp()), $5)
				- GREATEST(e.started_at, $4))))::bigint FROM time_entries e WHERE e.account_id = $1 AND e.goal_id = chosen.goal_id
				AND e.started_at < $5 AND COALESCE(e.ended_at, statement_timestamp()) > $4), 0),
			EXISTS (SELECT 1 FROM running WHERE goal_id = chosen.goal_id),
			`+pomodoroForFocus+`
		FROM chosen`, account, day, week, week, focus.WeekEndsAt, preferredTask, preferGoalOnly).Scan(&task.ID, &task.Title, &task.Notes, &task.GoalID, &task.Day, &task.CompletedAt, &task.SeriesID, &task.SeriesDay, &task.Color, &task.ArchivedAt, &task.CreatedAt,
		&focus.GoalTitle, &focus.GoalColor, &focus.EntryID, &focus.StartedAt, &focus.TrackedSeconds, &focus.Now,
		&focus.GoalTarget, &focus.GoalSeconds, &focus.GoalRunning, &focus.Pomodoro)
	if errors.Is(err, pgx.ErrNoRows) {
		return Focus{Now: time.Now().UTC()}, nil
	}
	if err == nil {
		focus.Task = &task
		if focus.Pomodoro == nil {
			focus.Pomodoro = &Pomodoro{WorkMinutes: 25, BreakMinutes: 5, Sound: "soft"}
		}
	}
	return focus, err
}

type TimerStatus struct {
	TaskID    *int64     `json:"taskId"`
	EntryID   *int64     `json:"entryId"`
	StartedAt *time.Time `json:"startedAt"`
}

func (s Planner) TimerStatus(ctx context.Context, account int64) (TimerStatus, error) {
	var status TimerStatus
	err := s.DB.QueryRow(ctx, "SELECT task_id, id, started_at FROM time_entries WHERE account_id = $1 AND ended_at IS NULL",
		account).Scan(&status.TaskID, &status.EntryID, &status.StartedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		err = nil
	}
	return status, err
}

func (s Planner) StartTimer(ctx context.Context, account, taskID int64, day time.Time) error {
	return s.write(ctx, func(tx pgx.Tx) error {
		var active bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (
			SELECT 1 FROM time_entries WHERE account_id = $1 AND ended_at IS NULL
		)`, account).Scan(&active); err != nil {
			return err
		}
		if active {
			return ErrConflict
		}
		var started time.Time
		err := tx.QueryRow(ctx, `
			INSERT INTO time_entries (account_id, task_id, goal_id, started_at)
			SELECT t.assignee_id, t.id, t.goal_id, clock_timestamp()
			FROM tasks t WHERE t.assignee_id = $1 AND t.id = $2 AND t.deleted_at IS NULL AND t.archived_at IS NULL
			AND EXISTS (SELECT 1 FROM accounts WHERE id=$1 AND disabled_at IS NULL)
			AND t.completed_at IS NULL AND (t.planned_date = $3 OR (t.planned_date < $3 AND t.series_id IS NULL))
			RETURNING started_at
		`, account, taskID, day).Scan(&started)
		if err != nil {
			return err
		}
		return startPomodoroWork(ctx, tx, account, taskID, started)
	})
}

func (s Planner) PauseActiveTimer(ctx context.Context, account int64) error {
	return s.write(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE time_entries SET ended_at = GREATEST(clock_timestamp(), started_at + interval '1 microsecond')
			WHERE account_id = $1 AND ended_at IS NULL`, account)
		return err
	})
}

func (s Planner) PauseTimer(ctx context.Context, account, entryID int64) (int64, error) {
	var taskID int64
	err := s.write(ctx, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `UPDATE time_entries SET ended_at = GREATEST(clock_timestamp(), started_at + interval '1 microsecond')
			WHERE account_id = $1 AND id = $2 AND ended_at IS NULL RETURNING task_id`, account, entryID).Scan(&taskID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrConflict
		}
		return err
	})
	return taskID, err
}

type Entry struct {
	ID        int64     `json:"id"`
	TaskID    int64     `json:"taskId"`
	TaskTitle string    `json:"taskTitle"`
	GoalTitle *string   `json:"goalTitle"`
	GoalColor *string   `json:"goalColor"`
	Start     time.Time `json:"start"`
	End       time.Time `json:"end"`
	Seconds   int64     `json:"seconds"`
}

func (s Planner) GoalSeconds(ctx context.Context, account int64, start, end time.Time) (int64, error) {
	var seconds int64
	err := s.DB.QueryRow(ctx, `SELECT COALESCE(SUM(floor(EXTRACT(EPOCH FROM
		LEAST(COALESCE(ended_at, statement_timestamp()), $3::timestamptz) - GREATEST(started_at, $2::timestamptz)))), 0)::bigint
		FROM time_entries WHERE account_id = $1 AND goal_id IS NOT NULL AND started_at < $3
			AND COALESCE(ended_at, statement_timestamp()) > $2`, account, start, end).Scan(&seconds)
	return seconds, err
}

func (s Planner) Entries(ctx context.Context, account int64, start, end time.Time) ([]Entry, error) {
	rows, err := s.DB.Query(ctx, `
		SELECT e.id, e.task_id, t.title, g.title, g.color, e.started_at, e.ended_at,
			floor(EXTRACT(EPOCH FROM LEAST(e.ended_at, $3::timestamptz) - GREATEST(e.started_at, $2::timestamptz)))::bigint
		FROM time_entries e JOIN tasks t ON t.id = e.task_id LEFT JOIN goals g ON g.id = e.goal_id
		WHERE e.account_id = $1 AND e.started_at < $3 AND e.ended_at > $2
		ORDER BY e.started_at DESC, e.id DESC`, account, start, end)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Entry])
}

func (s Planner) RunningEntry(ctx context.Context, account int64, start, end time.Time) (*Entry, error) {
	var entry Entry
	err := s.DB.QueryRow(ctx, `
		SELECT e.id, e.task_id, t.title, g.title, g.color, e.started_at, now(),
			floor(EXTRACT(EPOCH FROM GREATEST(LEAST(now(), $3::timestamptz) - GREATEST(e.started_at, $2::timestamptz), interval '0 seconds')))::bigint
		FROM time_entries e JOIN tasks t ON t.id = e.task_id LEFT JOIN goals g ON g.id = e.goal_id
		WHERE e.account_id = $1 AND e.ended_at IS NULL AND e.started_at < $3 AND now() > $2`,
		account, start, end).Scan(&entry.ID, &entry.TaskID, &entry.TaskTitle, &entry.GoalTitle, &entry.GoalColor,
		&entry.Start, &entry.End, &entry.Seconds)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &entry, err
}

func (s Planner) SaveEntry(ctx context.Context, account int64, entry Entry) error {
	return s.write(ctx, func(tx pgx.Tx) error {
		var goalID *int64
		if err := tx.QueryRow(ctx, `SELECT goal_id FROM tasks WHERE id = $2 AND ((assignee_id = $1 AND deleted_at IS NULL) OR
			EXISTS (SELECT 1 FROM time_entries WHERE id = $3 AND account_id = $1 AND task_id = $2))`,
			account, entry.TaskID, entry.ID).Scan(&goalID); err != nil {
			return err
		}
		var overlaps bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (
			SELECT 1 FROM time_entries WHERE account_id = $1 AND id <> $2 AND started_at < $4
				AND (ended_at IS NULL OR ended_at > $3)
		)`, account, entry.ID, entry.Start, entry.End).Scan(&overlaps); err != nil {
			return err
		}
		if overlaps {
			return ErrOverlap
		}
		if entry.ID == 0 {
			_, err := tx.Exec(ctx, `INSERT INTO time_entries (account_id, task_id, goal_id, started_at, ended_at)
				VALUES ($1, $2, $3, $4, $5)`, account, entry.TaskID, goalID, entry.Start, entry.End)
			return err
		}
		result, err := tx.Exec(ctx, `UPDATE time_entries SET task_id = $3,
			goal_id = CASE WHEN task_id = $3 THEN goal_id ELSE $4 END,
			started_at = $5, ended_at = $6 WHERE account_id = $1 AND id = $2 AND ended_at IS NOT NULL`,
			account, entry.ID, entry.TaskID, goalID, entry.Start, entry.End)
		if err == nil && result.RowsAffected() == 0 {
			return pgx.ErrNoRows
		}
		return err
	})
}

type Reflection struct {
	Wins      string `json:"wins"`
	Obstacles string `json:"obstacles"`
	NextSteps string `json:"nextSteps"`
}

type GoalHours struct {
	ID            int64  `json:"id"`
	Title         string `json:"title"`
	Color         string `json:"color"`
	TargetMinutes int    `json:"targetMinutes"`
	Seconds       int64  `json:"seconds"`
}

type Review struct {
	Goals        []GoalHours `json:"goals"`
	GoalSeconds  int64       `json:"goalSeconds"`
	OtherSeconds int64       `json:"otherSeconds"`
	Reflection   Reflection  `json:"reflection"`
}

func (s Planner) Review(ctx context.Context, account int64, week, start, end time.Time) (Review, error) {
	review := Review{Goals: []GoalHours{}}
	rows, err := s.DB.Query(ctx, `
		WITH worked AS (
			SELECT goal_id,
				SUM(floor(EXTRACT(EPOCH FROM LEAST(ended_at, $4::timestamptz) - GREATEST(started_at, $3::timestamptz))))::bigint AS seconds
			FROM time_entries WHERE account_id = $1 AND started_at < $4 AND ended_at > $3 GROUP BY goal_id
		)
		SELECT g.id, g.title, g.color, CASE WHEN g.deleted_at < $4 THEN 0 ELSE COALESCE(target.minutes, 0) END, COALESCE(w.seconds, 0)
		FROM goals g LEFT JOIN worked w ON w.goal_id = g.id
		LEFT JOIN LATERAL (SELECT minutes FROM goal_targets WHERE goal_id = g.id AND account_id = $1 AND week_start <= $2
			ORDER BY week_start DESC LIMIT 1) AS target ON true
		WHERE w.seconds IS NOT NULL OR (EXISTS (SELECT 1 FROM accessible_goals WHERE account_id = $1 AND goal_id = g.id)
			AND target.minutes IS NOT NULL AND (g.archived_at IS NULL OR g.archived_at >= $3)
			AND (g.deleted_at IS NULL OR g.deleted_at >= $4))
		UNION ALL SELECT 0, '', '', 0, seconds FROM worked WHERE goal_id IS NULL
		ORDER BY id`, account, week, start, end)
	if err != nil {
		return review, err
	}
	goals, err := pgx.CollectRows(rows, pgx.RowToStructByPos[GoalHours])
	if err != nil {
		return review, err
	}
	for _, goal := range goals {
		if goal.ID == 0 {
			review.OtherSeconds = goal.Seconds
		} else {
			review.Goals = append(review.Goals, goal)
			review.GoalSeconds += goal.Seconds
		}
	}
	err = s.DB.QueryRow(ctx, `SELECT wins, obstacles, next_steps FROM weekly_reviews WHERE account_id = $1 AND week_start = $2`,
		account, week).Scan(&review.Reflection.Wins, &review.Reflection.Obstacles, &review.Reflection.NextSteps)
	if errors.Is(err, pgx.ErrNoRows) {
		err = nil
	}
	return review, err
}

func (s Planner) SaveReflection(ctx context.Context, account int64, week time.Time, reflection Reflection) error {
	_, err := s.DB.Exec(ctx, `INSERT INTO weekly_reviews (account_id, week_start, wins, obstacles, next_steps)
		VALUES ($1, $2, $3, $4, $5) ON CONFLICT (account_id, week_start)
		DO UPDATE SET wins = EXCLUDED.wins, obstacles = EXCLUDED.obstacles, next_steps = EXCLUDED.next_steps`,
		account, week, reflection.Wins, reflection.Obstacles, reflection.NextSteps)
	return err
}
