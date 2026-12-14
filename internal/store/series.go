package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

type Rule struct {
	Frequency   string   `json:"frequency"`
	Every       int      `json:"every"`
	Weekdays    []int16  `json:"weekdays"`
	End         *string  `json:"end"`
	MonthAtEnd  bool     `json:"monthAtEnd"`
	ShortMonths bool     `json:"shortMonths"`
	SkipDates   []string `json:"skipDates"`
}

func (s Planner) Rule(ctx context.Context, account, id int64) (Rule, error) {
	var rule Rule
	err := s.DB.QueryRow(ctx, `SELECT frequency, repeat_every, weekdays, to_char(end_date, 'YYYY-MM-DD'),
		month_at_end, short_months, ARRAY(SELECT to_char(d, 'YYYY-MM-DD') FROM unnest(skip_dates) AS d ORDER BY d)
		FROM task_series WHERE account_id = $1 AND id = $2`, account, id).
		Scan(&rule.Frequency, &rule.Every, &rule.Weekdays, &rule.End, &rule.MonthAtEnd, &rule.ShortMonths, &rule.SkipDates)
	return rule, err
}

func (s Planner) Materialize(ctx context.Context, account int64, start, end time.Time) error {
	var found bool
	if err := s.DB.QueryRow(ctx, dueOccurrencesSQL+"SELECT EXISTS (SELECT 1 FROM due)", account, start, end).
		Scan(&found); err != nil || !found {
		return err
	}
	return s.write(ctx, func(tx pgx.Tx) error { return materialize(ctx, tx, account, start, end) })
}

// Use the same occurrence calculation for the fast read check and the insert.
// The insert rechecks inside the write transaction when there are new dates.
const dueOccurrencesSQL = `
		WITH days AS (
			SELECT $2::date + n AS day FROM generate_series(0, $3::date - $2::date - 1) AS n
		), due AS (
			SELECT s.*, d.day FROM task_series s CROSS JOIN days d
			WHERE s.account_id = $1 AND d.day >= s.start_date AND (s.end_date IS NULL OR d.day <= s.end_date)
			  AND NOT (d.day = ANY(s.skip_dates))
			  AND (d.day = s.start_date OR CASE s.frequency
				WHEN 'daily' THEN (d.day - s.start_date) % s.repeat_every = 0
				WHEN 'weekly' THEN EXTRACT(ISODOW FROM d.day)::smallint = ANY(s.weekdays)
					AND ((d.day - date_trunc('week', s.start_date::timestamp)::date) / 7) % s.repeat_every = 0
				WHEN 'monthly' THEN EXTRACT(DAY FROM d.day) = CASE
					WHEN s.month_at_end THEN EXTRACT(DAY FROM date_trunc('month', d.day::timestamp) + interval '1 month - 1 day')
					WHEN s.short_months THEN LEAST(EXTRACT(DAY FROM s.start_date), EXTRACT(DAY FROM date_trunc('month', d.day::timestamp) + interval '1 month - 1 day'))
					ELSE EXTRACT(DAY FROM s.start_date) END
					AND ((EXTRACT(YEAR FROM d.day) - EXTRACT(YEAR FROM s.start_date)) * 12
						+ EXTRACT(MONTH FROM d.day) - EXTRACT(MONTH FROM s.start_date))::int % s.repeat_every = 0
			  END)
			  AND NOT EXISTS (SELECT 1 FROM tasks WHERE series_id = s.id AND series_day = d.day)
		)
`

func materialize(ctx context.Context, tx pgx.Tx, account int64, start, end time.Time) error {
	_, err := tx.Exec(ctx, dueOccurrencesSQL+`
		INSERT INTO tasks (account_id, assignee_id, title, notes, goal_id, planned_date, position, series_id, series_day, color)
		SELECT account_id, account_id, title, notes, goal_id, day,
			COALESCE((SELECT max(position) FROM tasks WHERE assignee_id = $1 AND planned_date = due.day), 0)
			+ row_number() OVER (PARTITION BY day ORDER BY id), id, day, color FROM due
		ON CONFLICT (series_id, series_day) DO NOTHING`, account, start, end)
	return err
}

func (s Planner) SaveSeries(ctx context.Context, account int64, task Task, rule Rule, start, end *time.Time) error {
	return s.write(ctx, func(tx pgx.Tx) error {
		var oldSeries *int64
		var pivot *time.Time
		if task.ID != 0 {
			if err := tx.QueryRow(ctx, `SELECT series_id, series_day FROM tasks WHERE id = $1 AND assignee_id = $2 AND NOT activity AND deleted_at IS NULL AND archived_at IS NULL
				AND NOT EXISTS (SELECT 1 FROM goals WHERE id = tasks.goal_id AND shared)`,
				task.ID, account).Scan(&oldSeries, &pivot); err != nil {
				return err
			}
		}
		if pivot != nil && (start == nil || pivot.Format(time.DateOnly) != start.Format(time.DateOnly)) ||
			rule.Frequency == "none" && oldSeries == nil {
			return ErrConflict
		}
		if task.GoalID != nil {
			var valid bool
			if err := tx.QueryRow(ctx, "SELECT true FROM goals WHERE id = $1 AND account_id = $2 AND NOT shared AND deleted_at IS NULL",
				*task.GoalID, account).Scan(&valid); err != nil {
				return err
			}
		}
		var newSeries *int64
		if rule.Frequency != "none" {
			var id int64
			if err := tx.QueryRow(ctx, `INSERT INTO task_series
				(account_id, title, notes, goal_id, start_date, end_date, frequency, repeat_every, weekdays, color, month_at_end, short_months, skip_dates)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13::text[]::date[]) RETURNING id`,
				account, task.Title, task.Notes, task.GoalID, start, end, rule.Frequency, rule.Every, rule.Weekdays,
				task.Color, rule.MonthAtEnd, rule.ShortMonths, rule.SkipDates).Scan(&id); err != nil {
				return err
			}
			newSeries = &id
		}
		if oldSeries != nil {
			// Keep earlier occurrences and any future instance with individual changes or time.
			if _, err := tx.Exec(ctx, "UPDATE task_series SET end_date = $2::date - 1 WHERE id = $1", oldSeries, pivot); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `DELETE FROM tasks t WHERE series_id = $1 AND series_day >= $2 AND id <> $3
				AND NOT series_exception AND NOT EXISTS (SELECT 1 FROM time_entries WHERE task_id = t.id)`, oldSeries, pivot, task.ID); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE tasks SET series_id = $4, series_day = CASE WHEN $4::bigint IS NULL THEN NULL ELSE series_day END
				WHERE series_id = $1 AND series_day >= $2 AND id <> $3`, oldSeries, pivot, task.ID, newSeries); err != nil {
				return err
			}
		}
		if task.ID == 0 {
			return materialize(ctx, tx, account, *start, start.AddDate(0, 0, 1))
		}
		_, err := tx.Exec(ctx, `UPDATE tasks SET title = $2, notes = $3, goal_id = $4, planned_date = $5,
			series_id = $6, series_day = CASE WHEN $6::bigint IS NULL THEN NULL ELSE $5::date END,
			color = $7, series_exception = false WHERE id = $1`, task.ID, task.Title, task.Notes, task.GoalID, start, newSeries, task.Color)
		return err
	})
}
