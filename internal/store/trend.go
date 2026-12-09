package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

type TrendWeek struct {
	Week           string `json:"week"`
	Seconds        int64  `json:"seconds"`
	AverageSeconds int64  `json:"averageSeconds"`
}

func (s Planner) Trend(ctx context.Context, account int64, week time.Time) ([]TrendWeek, error) {
	// Six visible weeks plus three weeks to seed the moving average.
	dates := make([]time.Time, 10)
	for i := range dates {
		dates[i] = week.AddDate(0, 0, (i-8)*7)
	}
	rows, err := s.DB.Query(ctx, `
		WITH boundaries AS (
			SELECT ord, instant AS start, lead(instant) OVER (ORDER BY ord) AS stop
			FROM unnest($2::timestamptz[]) WITH ORDINALITY AS b(instant, ord)
		)
		SELECT COALESCE(SUM(floor(EXTRACT(EPOCH FROM LEAST(e.ended_at, b.stop) - GREATEST(e.started_at, b.start))))
			FILTER (WHERE e.id IS NOT NULL), 0)::bigint
		FROM boundaries b LEFT JOIN time_entries e
			ON e.account_id = $1 AND e.goal_id IS NOT NULL AND e.started_at < b.stop AND e.ended_at > b.start
		WHERE b.stop IS NOT NULL GROUP BY b.ord ORDER BY b.ord`, account, dates)
	if err != nil {
		return nil, err
	}
	seconds, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return nil, err
	}
	result := make([]TrendWeek, 0, 6)
	for i := 3; i < len(seconds); i++ {
		average := (seconds[i-3] + seconds[i-2] + seconds[i-1] + seconds[i]) / 4
		result = append(result, TrendWeek{Week: dates[i].Format(time.DateOnly), Seconds: seconds[i], AverageSeconds: average})
	}
	return result, nil
}
