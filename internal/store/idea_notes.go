package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

const IdeaNotesLimit = 50

var ErrIdeaNotes = errors.New("too many idea notes")

type IdeaNote struct {
	ID        int64     `json:"id"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"createdAt"`
}

func (s Planner) SetIdeaNote(ctx context.Context, account, ideaID, id int64, body string) error {
	return s.write(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT i.id FROM ideas i
			JOIN accessible_ideas access ON access.idea_id=i.id AND access.account_id=$1
			WHERE i.id=$2 AND access.can_edit FOR UPDATE OF i`, account, ideaID).Scan(&ideaID); err != nil {
			return err
		}
		var err error
		switch {
		case id == 0:
			result, insertErr := tx.Exec(ctx, `INSERT INTO idea_notes (idea_id,body) SELECT $1,$2
				WHERE (SELECT count(*) FROM idea_notes WHERE idea_id=$1) < $3`, ideaID, body, IdeaNotesLimit)
			if insertErr == nil && result.RowsAffected() == 0 {
				return ErrIdeaNotes
			}
			err = insertErr
		case body == "":
			result, deleteErr := tx.Exec(ctx, "DELETE FROM idea_notes WHERE idea_id=$1 AND id=$2", ideaID, id)
			if deleteErr == nil && result.RowsAffected() == 0 {
				return pgx.ErrNoRows
			}
			err = deleteErr
		default:
			err = tx.QueryRow(ctx, "UPDATE idea_notes SET body=$3 WHERE idea_id=$1 AND id=$2 RETURNING id", ideaID, id, body).Scan(&id)
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "UPDATE ideas SET updated_at=now() WHERE id=$1", ideaID)
		return err
	})
}
