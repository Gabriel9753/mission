package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

type PomodoroPhase struct {
	ID            int64      `json:"id"`
	Kind          string     `json:"kind"`
	TargetSeconds int        `json:"targetSeconds"`
	ElapsedMS     int64      `json:"elapsedMs"`
	RunningSince  *time.Time `json:"runningSince"`
}

type Pomodoro struct {
	Enabled      bool           `json:"enabled"`
	WorkMinutes  int            `json:"workMinutes"`
	BreakMinutes int            `json:"breakMinutes"`
	Sound        string         `json:"sound"`
	Phase        *PomodoroPhase `json:"phase"`
}

const pomodoroForFocus = `(SELECT jsonb_build_object('enabled', m.enabled, 'workMinutes', m.work_minutes,
	'breakMinutes', m.break_minutes, 'sound', m.sound, 'phase', (SELECT jsonb_build_object('id', p.id, 'kind', p.kind,
	'targetSeconds', p.target_seconds, 'elapsedMs', p.elapsed_ms, 'runningSince', p.running_since)
	FROM pomodoro_phases p WHERE p.account_id=m.account_id AND p.task_id=m.task_id AND p.finished_at IS NULL))
	FROM task_pomodoros m WHERE m.account_id=$1 AND m.task_id=chosen.id)`

type PomodoroChange struct {
	TaskID       int64  `json:"taskId"`
	Action       string `json:"action"`
	Enabled      *bool  `json:"enabled"`
	WorkMinutes  int    `json:"workMinutes"`
	BreakMinutes int    `json:"breakMinutes"`
	Sound        string `json:"sound"`
	PhaseID      int64  `json:"phaseId"`
}

func (s Planner) ChangePomodoro(ctx context.Context, account int64, input PomodoroChange, day time.Time) error {
	return s.write(ctx, func(tx pgx.Tx) error {
		var task int64
		if err := tx.QueryRow(ctx, `SELECT id FROM tasks WHERE id=$2 AND assignee_id=$1 AND deleted_at IS NULL
			AND archived_at IS NULL AND completed_at IS NULL AND (activity OR planned_date=$3 OR (planned_date<$3 AND series_id IS NULL))
			AND EXISTS (SELECT 1 FROM accounts WHERE id=$1 AND disabled_at IS NULL) FOR UPDATE`, account, input.TaskID, day).Scan(&task); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO task_pomodoros (account_id, task_id) VALUES ($1,$2) ON CONFLICT DO NOTHING`, account, task); err != nil {
			return err
		}
		switch input.Action {
		case "settings":
			_, err := tx.Exec(ctx, `UPDATE task_pomodoros SET work_minutes=$3, break_minutes=$4, sound=$5 WHERE account_id=$1 AND task_id=$2`,
				account, task, input.WorkMinutes, input.BreakMinutes, input.Sound)
			return err
		case "enable":
			if input.Enabled != nil {
				return enablePomodoro(ctx, tx, account, task, *input.Enabled)
			}
		case "break":
			return beginPomodoroBreak(ctx, tx, account, task, input.PhaseID)
		case "reset":
			return resetPomodoro(ctx, tx, account, task, input.PhaseID)
		}
		return ErrConflict
	})
}

func enablePomodoro(ctx context.Context, tx pgx.Tx, account, task int64, enabled bool) error {
	result, err := tx.Exec(ctx, `UPDATE task_pomodoros SET enabled=$3 WHERE account_id=$1 AND task_id=$2 AND enabled<>$3`, account, task, enabled)
	if err != nil || result.RowsAffected() == 0 {
		return err
	}
	if !enabled {
		return settlePomodoro(ctx, tx, account, task, "", false, nil)
	}
	var onBreak bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pomodoro_phases WHERE account_id=$1 AND task_id=$2
		AND finished_at IS NULL AND kind='break')`, account, task).Scan(&onBreak); err != nil {
		return err
	}
	if onBreak {
		if err := pauseTaskTimer(ctx, tx, account, task); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE pomodoro_phases SET running_since=clock_timestamp()
			WHERE account_id=$1 AND task_id=$2 AND finished_at IS NULL`, account, task)
		return err
	}
	var activeAt time.Time
	err = tx.QueryRow(ctx, `SELECT clock_timestamp() FROM time_entries WHERE account_id=$1 AND task_id=$2 AND ended_at IS NULL`, account, task).Scan(&activeAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return startPomodoroWork(ctx, tx, account, task, activeAt)
}

func startPomodoroWork(ctx context.Context, tx pgx.Tx, account, task int64, started time.Time) error {
	var minutes int
	err := tx.QueryRow(ctx, `SELECT work_minutes FROM task_pomodoros WHERE account_id=$1 AND task_id=$2 AND enabled`, account, task).Scan(&minutes)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := settlePomodoro(ctx, tx, account, task, "break", true, &started); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO pomodoro_phases (account_id,task_id,kind,target_seconds,created_at,running_since)
		VALUES ($1,$2,'work',$3,$4,$4) ON CONFLICT (account_id,task_id) WHERE finished_at IS NULL
		DO UPDATE SET running_since=COALESCE(pomodoro_phases.running_since, EXCLUDED.running_since)`, account, task, minutes*60, started)
	return err
}

func beginPomodoroBreak(ctx context.Context, tx pgx.Tx, account, task, phase int64) error {
	var minutes int
	err := tx.QueryRow(ctx, `SELECT m.break_minutes FROM task_pomodoros m JOIN pomodoro_phases p USING(account_id,task_id)
		WHERE m.account_id=$1 AND m.task_id=$2 AND m.enabled AND p.id=$3 AND p.kind='work' AND p.finished_at IS NULL
		AND NOT EXISTS (SELECT 1 FROM time_entries WHERE account_id=$1 AND task_id<>$2 AND ended_at IS NULL)`, account, task, phase).Scan(&minutes)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrConflict
	}
	if err != nil {
		return err
	}
	if err := pauseTaskTimer(ctx, tx, account, task); err != nil {
		return err
	}
	var started time.Time
	if err := tx.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&started); err != nil {
		return err
	}
	if err := settlePomodoro(ctx, tx, account, task, "work", true, &started); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO pomodoro_phases (account_id,task_id,kind,target_seconds,created_at,running_since)
		VALUES ($1,$2,'break',$3,$4,$4)`, account, task, minutes*60, started)
	return err
}

func pauseTaskTimer(ctx context.Context, tx pgx.Tx, account, task int64) error {
	_, err := tx.Exec(ctx, `UPDATE time_entries SET ended_at=GREATEST(clock_timestamp(),started_at+interval '1 microsecond')
		WHERE account_id=$1 AND task_id=$2 AND ended_at IS NULL`, account, task)
	return err
}

func resetPomodoro(ctx context.Context, tx pgx.Tx, account, task, phase int64) error {
	var kind string
	var target int
	var started time.Time
	var running bool
	err := tx.QueryRow(ctx, `WITH boundary AS (
			SELECT p.id, clock_timestamp() AS stamp, p.running_since IS NOT NULL AS running
			FROM pomodoro_phases p JOIN task_pomodoros m USING (account_id,task_id)
			WHERE p.account_id=$1 AND p.task_id=$2 AND p.id=$3 AND m.enabled AND p.finished_at IS NULL
		)
		UPDATE pomodoro_phases p SET elapsed_ms=p.elapsed_ms + CASE WHEN p.running_since IS NULL THEN 0
			ELSE GREATEST(0, floor(extract(epoch FROM (b.stamp-p.running_since))*1000)::bigint) END,
			running_since=NULL, finished_at=b.stamp, was_reset=true
		FROM boundary b WHERE p.id=b.id RETURNING p.kind,p.target_seconds,b.stamp,b.running`, account, task, phase).
		Scan(&kind, &target, &started, &running)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrConflict
	}
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO pomodoro_phases (account_id,task_id,kind,target_seconds,created_at,running_since)
		VALUES ($1,$2,$3,$4,$5::timestamptz,CASE WHEN $6::boolean THEN $5::timestamptz END)`, account, task, kind, target, started, running)
	return err
}

func settlePomodoro(ctx context.Context, tx pgx.Tx, account, task int64, kind string, finish bool, at *time.Time) error {
	_, err := tx.Exec(ctx, `WITH boundary AS (SELECT COALESCE($5::timestamptz, clock_timestamp()) AS stamp)
		UPDATE pomodoro_phases SET elapsed_ms=elapsed_ms + CASE WHEN running_since IS NULL THEN 0
			ELSE GREATEST(0, floor(extract(epoch FROM (boundary.stamp-running_since))*1000)::bigint) END,
			running_since=NULL, finished_at=CASE WHEN $4::boolean THEN boundary.stamp END
		FROM boundary WHERE account_id=$1 AND task_id=$2 AND ($3='' OR kind=$3) AND finished_at IS NULL`, account, task, kind, finish, at)
	return err
}
