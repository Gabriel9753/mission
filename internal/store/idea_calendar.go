package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

type IdeaDayCount struct {
	Day   string `json:"day"`
	Count int    `json:"count"`
}

func (s Planner) IdeaActivity(ctx context.Context, account int64, month time.Time, scope int64) ([]IdeaDayCount, error) {
	rows, err := s.DB.Query(ctx, `SELECT to_char(i.created_at AT TIME ZONE $4::text,'YYYY-MM-DD'), count(*)
		FROM ideas i JOIN accessible_ideas access ON access.idea_id=i.id
		WHERE access.account_id=$1 AND i.created_at >= $2 AND i.created_at < $3
		AND ($5::bigint=-1 OR COALESCE(i.collection_id,0)=$5)
		GROUP BY 1 ORDER BY 1`, account, month, month.AddDate(0, 1, 0), month.Location().String(), scope)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[IdeaDayCount])
}

type IdeaCalendarEntry struct {
	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	CreatedAt time.Time `json:"createdAt"`
	Archived  bool      `json:"archived"`
}

func (s Planner) IdeasCreatedOn(ctx context.Context, account int64, day time.Time, offset, limit int, scope int64) ([]IdeaCalendarEntry, error) {
	rows, err := s.DB.Query(ctx, `SELECT i.id, COALESCE(NULLIF(i.title,''),NULLIF(l.title,''),
			NULLIF(left(split_part(btrim(regexp_replace(i.body,$6,'','g'), E' \r\n\t'),chr(10),1),160),''),
			(SELECT f.name FROM idea_files f WHERE f.idea_id=i.id ORDER BY f.id LIMIT 1),''),
		i.created_at, NOT `+activeIdea+`
		FROM ideas i JOIN accessible_ideas access ON access.idea_id=i.id
		LEFT JOIN LATERAL (SELECT title FROM idea_links WHERE idea_id=i.id ORDER BY position,id LIMIT 1) l ON true
		WHERE access.account_id=$1 AND i.created_at >= $2 AND i.created_at < $3
		AND ($7::bigint=-1 OR COALESCE(i.collection_id,0)=$7)
		ORDER BY i.created_at DESC, i.id DESC OFFSET $4 LIMIT $5`, account, day, day.AddDate(0, 0, 1), offset, limit, inlineImage.String(), scope)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[IdeaCalendarEntry])
}
