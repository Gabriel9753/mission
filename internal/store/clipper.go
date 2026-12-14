package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var ErrClipperSession = errors.New("invalid clipper session")

func (s Accounts) DeleteClipperSession(ctx context.Context, digest []byte) error {
	_, err := s.DB.Exec(ctx, "DELETE FROM sessions WHERE token_hash=$1 AND scope='clipper'", digest)
	return err
}

func (s Planner) ClipIdea(ctx context.Context, digest []byte, key pgtype.UUID, body, source string) (int64, error) {
	var entry CapturedEntry
	err := s.write(ctx, func(tx pgx.Tx) error {
		// Lock the account before the session, matching the order used for password changes.
		var account int64
		err := tx.QueryRow(ctx, `SELECT id FROM accounts
			WHERE id=(SELECT account_id FROM sessions WHERE token_hash=$1 AND scope='clipper' AND expires_at>now())
				AND disabled_at IS NULL FOR SHARE`, digest).Scan(&account)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrClipperSession
		}
		if err != nil {
			return err
		}
		var active bool
		err = tx.QueryRow(ctx, `SELECT true FROM sessions
			WHERE token_hash=$1 AND account_id=$2 AND scope='clipper' AND expires_at>now() FOR SHARE`,
			digest, account).Scan(&active)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrClipperSession
		}
		if err != nil {
			return err
		}
		entry, err = captureEntry(ctx, tx, account, key, "idea", "", body, source, nil)
		return err
	})
	return entry.ID, err
}
