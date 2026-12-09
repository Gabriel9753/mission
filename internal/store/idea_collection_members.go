package store

import (
	"context"

	"github.com/jackc/pgx/v5"
)

type IdeaCollectionMember struct {
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	CanAdd      bool   `json:"canAdd"`
	CanEdit     bool   `json:"canEdit"`
}

func (s Planner) IdeaCollectionMembers(ctx context.Context, account, collection int64) ([]IdeaCollectionMember, error) {
	var members []IdeaCollectionMember
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		var id int64
		if err := tx.QueryRow(ctx, "SELECT id FROM idea_collections WHERE id=$1 AND account_id=$2 FOR KEY SHARE", collection, account).Scan(&id); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT a.username,a.display_name,m.can_add,m.can_edit
			FROM idea_collection_members m JOIN accounts a ON a.id=m.account_id
			WHERE m.collection_id=$1 ORDER BY a.username`, collection)
		if err != nil {
			return err
		}
		members, err = pgx.CollectRows(rows, pgx.RowToStructByPos[IdeaCollectionMember])
		return err
	})
	return members, err
}

func (s Planner) SetIdeaCollectionMember(ctx context.Context, account, collection int64, username string, add, edit, remove bool) error {
	return s.write(ctx, func(tx pgx.Tx) error {
		var member int64
		err := tx.QueryRow(ctx, `SELECT a.id FROM idea_collections c CROSS JOIN accounts a
			WHERE c.id=$1 AND c.account_id=$2 AND a.username=$3 AND a.id<>$2
			AND ($4 OR a.disabled_at IS NULL)`, collection, account, username, remove).Scan(&member)
		if err != nil {
			return err
		}
		if remove {
			_, err = tx.Exec(ctx, "DELETE FROM idea_collection_members WHERE collection_id=$1 AND account_id=$2", collection, member)
		} else {
			_, err = tx.Exec(ctx, `INSERT INTO idea_collection_members (collection_id,account_id,can_add,can_edit) VALUES ($1,$2,$3,$4)
				ON CONFLICT (collection_id,account_id) DO UPDATE SET can_add=$3,can_edit=$4`, collection, member, add, edit)
		}
		if err != nil {
			return err
		}
		if remove || !edit {
			_, err = tx.Exec(ctx, `UPDATE ideas SET summary_requested_at=NULL
				WHERE collection_id=$1 AND account_id=$2 AND summary_requested_at IS NOT NULL`, collection, member)
			if err != nil {
				return err
			}
		}
		if add && !remove {
			return nil
		}
		_, err = tx.Exec(ctx, "UPDATE accounts SET share_collection_id=NULL WHERE id=$1 AND share_collection_id=$2", member, collection)
		return err
	})
}
