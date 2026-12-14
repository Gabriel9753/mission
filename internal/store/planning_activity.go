package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

type PlanningActivity struct {
	Day     string `json:"day"`
	Kind    string `json:"kind"`
	ID      int64  `json:"id"`
	Title   string `json:"title"`
	Created bool   `json:"created"`
}

func (s Planner) PlanningActivity(ctx context.Context, account int64, week time.Time) ([]PlanningActivity, error) {
	rows, err := s.DB.Query(ctx, `WITH daily AS (
		SELECT (event.happened_at AT TIME ZONE $4::text)::date AS day, event.idea_id, event.goal_id,
			bool_or(event.created) AS created, max(event.happened_at) AS latest
		FROM planning_activity event WHERE event.happened_at >= $2 AND event.happened_at < $3
			AND (event.idea_id IS NULL AND (event.account_id IS NULL OR event.account_id=$1) OR EXISTS (
				SELECT 1 FROM accessible_ideas access WHERE access.idea_id=event.idea_id AND access.account_id=$1
			))
		GROUP BY 1, event.idea_id, event.goal_id
	), items AS (
		SELECT d.day, 'idea' AS kind, i.id,
			COALESCE(NULLIF(i.title,''),NULLIF(l.title,''),NULLIF(left(split_part(btrim(regexp_replace(i.body,$5,'','g'), E' \r\n\t'),chr(10),1),160),''),
				(SELECT f.name FROM idea_files f WHERE f.idea_id=i.id ORDER BY f.id LIMIT 1),'') AS title, d.created, d.latest
		FROM daily d JOIN ideas i ON i.id=d.idea_id
		LEFT JOIN LATERAL (SELECT title FROM idea_links WHERE idea_id=i.id ORDER BY position,id LIMIT 1) l ON true
		UNION ALL
		SELECT d.day, 'goal', g.id, g.title, d.created, d.latest
		FROM daily d JOIN goals g ON g.id=d.goal_id WHERE g.deleted_at IS NULL AND EXISTS (
			SELECT 1 FROM accessible_goals a WHERE a.account_id=$1 AND a.goal_id=g.id)
	)
	SELECT to_char(day,'YYYY-MM-DD'),kind,id,title,created FROM items ORDER BY day,latest DESC,kind,id DESC`,
		account, week, week.AddDate(0, 0, 7), week.Location().String(), inlineImage.String())
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[PlanningActivity])
}
