package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

const activeIdea = "(i.archived_at IS NULL AND (i.pinned OR i.expires_at > now()))"

type IdeaCollection struct {
	ID            int64     `json:"id"`
	Title         string    `json:"title"`
	Description   string    `json:"description"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
	Pinned        bool      `json:"pinned"`
	Archived      bool      `json:"archived"`
	ActiveIdeas   int       `json:"activeIdeas"`
	ArchivedIdeas int       `json:"archivedIdeas"`
	Owner         bool      `json:"owner"`
	CanAdd        bool      `json:"canAdd"`
	CanEdit       bool      `json:"canEdit"`
	Shared        bool      `json:"shared"`
	OwnerName     string    `json:"ownerName"`
}

func (s Planner) IdeaCollections(ctx context.Context, account int64) ([]IdeaCollection, error) {
	rows, err := s.DB.Query(ctx, `SELECT c.id,c.title,c.description,c.created_at,
		GREATEST(c.updated_at,stats.last_idea_update) AS activity,c.pinned,
		c.archived_at IS NOT NULL OR (NOT c.pinned AND GREATEST(c.updated_at,stats.last_idea_update) <= now()-interval '336 hours') AS archived,
		stats.active_count,stats.archived_count,access.owner,access.can_add,access.can_edit,
		NOT access.owner OR EXISTS (SELECT 1 FROM idea_collection_members m WHERE m.collection_id=c.id),
		COALESCE(NULLIF(a.display_name,''),a.username)
		FROM accessible_idea_collections access JOIN idea_collections c ON c.id=access.collection_id
		JOIN accounts a ON a.id=c.account_id CROSS JOIN LATERAL (
			SELECT max(i.updated_at) AS last_idea_update, count(*) FILTER (WHERE `+activeIdea+`) AS active_count,
				count(*) FILTER (WHERE NOT `+activeIdea+`) AS archived_count
			FROM ideas i WHERE i.collection_id=c.id
		) stats WHERE access.account_id=$1 ORDER BY archived, c.pinned DESC, activity DESC, c.id DESC`, account)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[IdeaCollection])
}

func (s Planner) SaveIdeaCollection(ctx context.Context, account, id int64, title, description string) (int64, error) {
	if id == 0 {
		err := s.DB.QueryRow(ctx, `INSERT INTO idea_collections(account_id,title,description)
			VALUES ($1,$2,$3) RETURNING id`, account, title, description).Scan(&id)
		return id, err
	}
	err := s.DB.QueryRow(ctx, `UPDATE idea_collections SET title=$3,description=$4,updated_at=now()
		WHERE account_id=$1 AND id=$2 RETURNING id`, account, id, title, description).Scan(&id)
	return id, err
}

func (s Planner) SetIdeaCollection(ctx context.Context, account, id int64, action string, state bool) error {
	var query string
	switch action {
	case "pin":
		query = "UPDATE idea_collections SET pinned=$3,updated_at=now() WHERE account_id=$1 AND id=$2"
	case "archive":
		query = `UPDATE idea_collections SET archived_at=CASE WHEN $3 THEN COALESCE(archived_at,now()) END, updated_at=now()
			WHERE account_id=$1 AND id=$2`
	case "delete":
		return s.write(ctx, func(tx pgx.Tx) error {
			result, err := tx.Exec(ctx, "DELETE FROM idea_collections WHERE account_id=$1 AND id=$2", account, id)
			if err == nil && result.RowsAffected() == 0 {
				return pgx.ErrNoRows
			}
			return err
		})
	default:
		return ErrConflict
	}
	result, err := s.DB.Exec(ctx, query, account, id, state)
	if err == nil && result.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return err
}

func (s Planner) MoveIdea(ctx context.Context, account, id int64, collection *int64) error {
	return s.write(ctx, func(tx pgx.Tx) error {
		if err := requireCollectionAdd(ctx, tx, account, collection); err != nil {
			return err
		}
		var before *int64
		if err := tx.QueryRow(ctx, `SELECT i.collection_id FROM ideas i
			JOIN accessible_ideas access ON access.idea_id=i.id AND access.account_id=$1
			WHERE i.id=$2 AND access.can_move FOR UPDATE OF i`, account, id).Scan(&before); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE ideas SET collection_id=$3,updated_at=now()
			WHERE account_id=$1 AND id=$2 AND collection_id IS DISTINCT FROM $3`, account, id, collection); err != nil {
			return err
		}
		if before != nil && (collection == nil || *before != *collection) {
			_, err := tx.Exec(ctx, "UPDATE idea_collections SET updated_at=now() WHERE account_id=$1 AND id=$2", account, *before)
			return err
		}
		return nil
	})
}

func requireCollectionAdd(ctx context.Context, tx pgx.Tx, account int64, collection *int64) error {
	if collection == nil {
		return nil
	}
	var id int64
	return tx.QueryRow(ctx, "SELECT collection_id FROM accessible_idea_collections WHERE account_id=$1 AND collection_id=$2 AND can_add", account, *collection).Scan(&id)
}

func insertIdea(ctx context.Context, tx pgx.Tx, account int64, title, body string, collection *int64, id *int64) error {
	if err := requireCollectionAdd(ctx, tx, account, collection); err != nil {
		return err
	}
	return tx.QueryRow(ctx, "INSERT INTO ideas (account_id,title,body,collection_id) VALUES ($1,$2,$3,$4) RETURNING id", account, title, body, collection).Scan(id)
}
