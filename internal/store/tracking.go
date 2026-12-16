package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

type Focus struct {
	EntryNote      string     `json:"entryNote"`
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
			SELECT id, task_id, started_at, goal_id, note FROM time_entries WHERE account_id = $1 AND ended_at IS NULL
		), chosen AS (
			SELECT t.* FROM tasks t LEFT JOIN running r ON r.task_id = t.id
			WHERE t.assignee_id = $1 AND t.deleted_at IS NULL AND t.archived_at IS NULL AND
				(r.id IS NOT NULL OR (t.completed_at IS NULL AND ((t.activity AND t.id=$6 AND NOT $7) OR t.planned_date = $2 OR (t.planned_date < $2 AND t.series_id IS NULL))))
			ORDER BY (r.id IS NOT NULL) DESC, (t.id = $6 AND (NOT $7 OR t.goal_id IS NOT NULL)) DESC, (t.goal_id IS NOT NULL) DESC,
				t.planned_date DESC, t.position, t.id LIMIT 1
		)
		SELECT COALESCE((SELECT note FROM running),''), `+taskFields+`,
			(SELECT title FROM goals WHERE id = chosen.goal_id), (SELECT color FROM goals WHERE id = chosen.goal_id),
			(SELECT id FROM running), (SELECT started_at FROM running),
			COALESCE((SELECT floor(SUM(EXTRACT(EPOCH FROM e.ended_at - e.started_at)))::bigint
				FROM time_entries e WHERE NOT chosen.activity AND e.account_id = $1 AND e.task_id = chosen.id AND e.ended_at IS NOT NULL), 0),
			statement_timestamp(),
			COALESCE((SELECT minutes FROM goal_targets WHERE account_id = $1 AND goal_id = chosen.goal_id
				AND week_start <= $3::date ORDER BY week_start DESC LIMIT 1), 0),
			COALESCE((SELECT floor(SUM(EXTRACT(EPOCH FROM LEAST(COALESCE(e.ended_at, statement_timestamp()), $5)
				- GREATEST(e.started_at, $4))))::bigint FROM time_entries e WHERE e.account_id = $1 AND e.goal_id = chosen.goal_id
				AND e.started_at < $5 AND COALESCE(e.ended_at, statement_timestamp()) > $4), 0),
			EXISTS (SELECT 1 FROM running WHERE goal_id = chosen.goal_id),
			`+pomodoroForFocus+`
		FROM chosen`, account, day, week, week, focus.WeekEndsAt, preferredTask, preferGoalOnly).Scan(&focus.EntryNote, &task.Activity, &task.ID, &task.Title, &task.Notes, &task.GoalID, &task.Day, &task.CompletedAt, &task.SeriesID, &task.SeriesDay, &task.Color, &task.ArchivedAt, &task.CreatedAt,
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

// Switching is atomic. If the new timer cannot start, the previous one keeps running.
func (s Planner) StartTimer(ctx context.Context, account, taskID int64, day time.Time, previous int64, note string) error {
	return s.write(ctx, func(tx pgx.Tx) error {
		var started time.Time
		if err := tx.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&started); err != nil {
			return err
		}
		if previous != 0 {
			if err := tx.QueryRow(ctx, `UPDATE time_entries SET ended_at=GREATEST($3, started_at + interval '1 microsecond')
				WHERE id=$2 AND account_id=$1 AND ended_at IS NULL AND task_id<>$4 RETURNING ended_at`, account, previous, started, taskID).Scan(&started); err != nil {
				return err
			}
		}
		var blocked bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM time_entries WHERE account_id=$1 AND (ended_at IS NULL OR ended_at>$2))`, account, started).Scan(&blocked); err != nil {
			return err
		}
		if blocked {
			return ErrOverlap
		}

		// Only the most recent block can be resumed. Never bridge another task or a manually booked range.
		result, err := tx.Exec(ctx, `WITH last AS (
				SELECT * FROM time_entries WHERE account_id=$1 ORDER BY started_at DESC LIMIT 1
			), resumed AS (
				DELETE FROM time_entries e USING last l, accounts a, tasks t
				WHERE e.id=l.id AND a.id=$1 AND t.id=$2 AND l.task_id=t.id AND l.timed
					AND l.goal_id IS NOT DISTINCT FROM t.goal_id AND a.merge_minutes>0
					AND l.ended_at >= $4::timestamptz - make_interval(mins=>a.merge_minutes)
				RETURNING e.started_at,e.note
			)
			INSERT INTO time_entries(account_id,task_id,goal_id,started_at,timed,resumed,note)
			SELECT t.assignee_id,t.id,t.goal_id,COALESCE(r.started_at,$4),true,r.started_at IS NOT NULL,
				concat_ws(chr(10),nullif(r.note,''),nullif($5::text,''))
			FROM tasks t LEFT JOIN resumed r ON true
			WHERE t.assignee_id=$1 AND t.id=$2 AND t.deleted_at IS NULL AND t.archived_at IS NULL
				AND EXISTS (SELECT 1 FROM accounts WHERE id=$1 AND disabled_at IS NULL)
				AND t.completed_at IS NULL AND (t.activity OR t.planned_date=$3 OR (t.planned_date<$3 AND t.series_id IS NULL))`, account, taskID, day, started, note)
		if err != nil {
			return err
		}
		if result.RowsAffected() != 1 {
			return ErrConflict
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
	Activity  bool      `json:"activity"`
	Note      string    `json:"note"`
	TaskNote  string    `json:"taskNote,omitempty"`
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
		SELECT t.activity,e.note,
			CASE WHEN t.assignee_id=$1 AND NOT t.activity AND e.note='' THEN left(t.notes,321) ELSE '' END,e.id, e.task_id, t.title, g.title, g.color, e.started_at, e.ended_at,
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
		SELECT t.activity,e.note,
			CASE WHEN t.assignee_id=$1 AND NOT t.activity AND e.note='' THEN left(t.notes,321) ELSE '' END,e.id, e.task_id, t.title, g.title, g.color, e.started_at, now(),
			floor(EXTRACT(EPOCH FROM GREATEST(LEAST(now(), $3::timestamptz) - GREATEST(e.started_at, $2::timestamptz), interval '0 seconds')))::bigint
		FROM time_entries e JOIN tasks t ON t.id = e.task_id LEFT JOIN goals g ON g.id = e.goal_id
		WHERE e.account_id = $1 AND e.ended_at IS NULL AND e.started_at < $3 AND now() > $2`,
		account, start, end).Scan(&entry.Activity, &entry.Note, &entry.TaskNote, &entry.ID, &entry.TaskID, &entry.TaskTitle, &entry.GoalTitle, &entry.GoalColor,
		&entry.Start, &entry.End, &entry.Seconds)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &entry, err
}

func (s Planner) SaveEntry(ctx context.Context, account int64, entry Entry, merge bool) error {
	return s.write(ctx, func(tx pgx.Tx) error {
		var goalID *int64
		if err := tx.QueryRow(ctx, `SELECT goal_id FROM tasks WHERE id = $2 AND ((assignee_id = $1 AND deleted_at IS NULL) OR
			EXISTS (SELECT 1 FROM time_entries WHERE id = $3 AND account_id = $1 AND task_id = $2))`,
			account, entry.TaskID, entry.ID).Scan(&goalID); err != nil {
			return err
		}
		// Retain the goal that was booked, even after the task has moved.
		if entry.ID != 0 {
			if err := tx.QueryRow(ctx, `SELECT CASE WHEN task_id=$3 THEN goal_id ELSE $4::bigint END
				FROM time_entries WHERE account_id=$1 AND id=$2 AND ended_at IS NOT NULL`, account, entry.ID, entry.TaskID, goalID).Scan(&goalID); err != nil {
				return err
			}
		}
		rows, err := tx.Query(ctx, `SELECT id,task_id,started_at,ended_at,note,goal_id IS NOT DISTINCT FROM $5::bigint
			FROM time_entries WHERE account_id=$1 AND id<>$2 AND started_at<$4 AND (ended_at IS NULL OR ended_at>$3)
			ORDER BY started_at`, account, entry.ID, entry.Start, entry.End, goalID)
		if err != nil {
			return err
		}
		defer rows.Close()
		var ids []int64
		for rows.Next() {
			var id, task int64
			var start time.Time
			var end *time.Time
			var note string
			var sameGoal bool
			if err := rows.Scan(&id, &task, &start, &end, &note, &sameGoal); err != nil {
				return err
			}
			if task != entry.TaskID || !sameGoal || end == nil && entry.End.Before(time.Now()) {
				return ErrOverlap
			}
			ids = append(ids, id)
			if start.Before(entry.Start) {
				entry.Start = start
			}
			if end != nil && end.After(entry.End) {
				entry.End = *end
			}
			if note != "" {
				if entry.Note != "" {
					entry.Note += "\n"
				}
				entry.Note += note
			}
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if len(ids) > 0 {
			if !merge {
				return ErrMerge
			}
			if _, err := tx.Exec(ctx, `UPDATE time_entries SET timed=false,ended_at=greatest(clock_timestamp(),started_at+interval '1 microsecond')
				WHERE account_id=$1 AND id=ANY($2) AND ended_at IS NULL`, account, ids); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, "DELETE FROM time_entries WHERE account_id=$1 AND id=ANY($2)", account, ids); err != nil {
				return err
			}
		}
		if entry.ID == 0 {
			_, err := tx.Exec(ctx, `INSERT INTO time_entries(account_id,task_id,goal_id,started_at,ended_at,note)
				VALUES ($1,$2,$3,$4,$5,$6)`, account, entry.TaskID, goalID, entry.Start, entry.End, entry.Note)
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE time_entries SET task_id=$3,goal_id=$4,started_at=$5,ended_at=$6,note=$7,
			timed=timed AND task_id=$3 AND started_at=$5 AND ended_at=$6
			WHERE account_id=$1 AND id=$2`, account, entry.ID, entry.TaskID, goalID, entry.Start, entry.End, entry.Note)
		return err
	})
}

func (s Planner) PurgeRemovedEntries(ctx context.Context) error {
	_, err := s.DB.Exec(ctx, "DELETE FROM removed_entries WHERE removed_at < now()-interval '1 minute'")
	return err
}

var ErrMerge = errors.New("merge confirmation needed")

func (s Planner) RemoveEntry(ctx context.Context, account, id int64, undo bool) error {
	return s.write(ctx, func(tx pgx.Tx) error {
		if !undo {
			return tx.QueryRow(ctx, `WITH removed AS (
					DELETE FROM time_entries WHERE account_id=$1 AND id=$2 AND ended_at IS NOT NULL RETURNING *
				) INSERT INTO removed_entries(account_id,id,task_id,goal_id,started_at,ended_at,note,timed)
					SELECT account_id,id,task_id,goal_id,started_at,ended_at,note,timed FROM removed RETURNING id`, account, id).Scan(&id)
		}
		err := tx.QueryRow(ctx, `WITH restored AS (
				DELETE FROM removed_entries r WHERE account_id=$1 AND id=$2
					AND removed_at >= now()-interval '1 minute' AND NOT EXISTS (
					SELECT 1 FROM time_entries e WHERE e.account_id=$1 AND e.started_at<r.ended_at AND (e.ended_at IS NULL OR e.ended_at>r.started_at)
				) RETURNING *
			) INSERT INTO time_entries(account_id,id,task_id,goal_id,started_at,ended_at,note,timed) OVERRIDING SYSTEM VALUE
				SELECT account_id,id,task_id,goal_id,started_at,ended_at,note,timed FROM restored RETURNING id`, account, id).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrConflict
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

func (s Planner) ActivityHistory(ctx context.Context, account, id int64) ([]Entry, error) {
	rows, err := s.DB.Query(ctx, `SELECT t.activity,e.note,
			CASE WHEN t.assignee_id=$1 AND NOT t.activity AND e.note='' THEN left(t.notes,321) ELSE '' END,e.id,e.task_id,t.title,g.title,g.color,e.started_at,e.ended_at,
		floor(EXTRACT(EPOCH FROM e.ended_at-e.started_at))::bigint
		FROM time_entries e JOIN tasks t ON t.id=e.task_id LEFT JOIN goals g ON g.id=e.goal_id
		WHERE e.account_id=$1 AND t.activity AND t.id=$2 AND e.ended_at IS NOT NULL ORDER BY e.started_at DESC`, account, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Entry])
}

func (s Planner) SaveEntryNote(ctx context.Context, account, id int64, note string) error {
	return s.write(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "UPDATE time_entries SET note=$3 WHERE account_id=$1 AND id=$2 RETURNING id", account, id, note).Scan(&id)
	})
}

func (s Planner) SaveTimerSettings(ctx context.Context, account int64, minutes int, minimum *int) error {
	_, err := s.DB.Exec(ctx, "UPDATE accounts SET merge_minutes=$2,minimum_timer_minutes=COALESCE($3,minimum_timer_minutes) WHERE id=$1", account, minutes, minimum)
	return err
}

func (s Planner) TimerSettings(ctx context.Context, account int64) (minutes, minimum int, err error) {
	err = s.DB.QueryRow(ctx, "SELECT merge_minutes,minimum_timer_minutes FROM accounts WHERE id=$1", account).Scan(&minutes, &minimum)
	return
}
