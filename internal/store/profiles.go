package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

var ErrEmailUsed = errors.New("email address already verified")
var ErrEmailRequired = errors.New("a verified email is required")

func (s Accounts) UpdateProfile(ctx context.Context, id int64, username, name string) (Account, error) {
	var account Account
	err := account.scan(s.DB.QueryRow(ctx, "UPDATE accounts SET username=$2, display_name=$3 WHERE id=$1 AND disabled_at IS NULL RETURNING "+accountFields, id, username, name))
	return account, accountConflict(err)
}

func (s Accounts) UpdateAvatar(ctx context.Context, id int64, image []byte) (Account, error) {
	var account Account
	err := account.scan(s.DB.QueryRow(ctx, `UPDATE accounts SET avatar=$2, avatar_version=CASE WHEN $2::bytea IS NULL THEN 0
		ELSE floor(extract(epoch FROM clock_timestamp()) * 1000)::bigint END WHERE id=$1 AND disabled_at IS NULL RETURNING `+accountFields, id, image))
	return account, err
}

func (s Accounts) ReadAvatar(ctx context.Context, id int64) ([]byte, error) {
	var image []byte
	err := s.DB.QueryRow(ctx, "SELECT avatar FROM accounts WHERE id=$1 AND avatar IS NOT NULL AND disabled_at IS NULL", id).Scan(&image)
	return image, err
}

func revokeCredentials(ctx context.Context, tx pgx.Tx, id int64, keep []byte) error {
	if err := deleteSessions(ctx, tx, id, keep); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, "DELETE FROM account_links WHERE account_id=$1 AND purpose='reset'", id)
	return err
}

func deleteSessions(ctx context.Context, tx pgx.Tx, id int64, keep []byte) error {
	_, err := tx.Exec(ctx, "DELETE FROM sessions WHERE account_id=$1 AND token_hash IS DISTINCT FROM $2", id, keep)
	return err
}

func (s Accounts) ChangePassword(ctx context.Context, id int64, old, next, keep []byte) error {
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		result, err := tx.Exec(ctx, "UPDATE accounts SET password_hash=$3 WHERE id=$1 AND password_hash=$2 AND disabled_at IS NULL", id, old, next)
		if err != nil {
			return err
		}
		if result.RowsAffected() == 0 {
			return pgx.ErrNoRows
		}
		return revokeCredentials(ctx, tx, id, keep)
	})
}

func (s Accounts) BeginVerifyEmail(ctx context.Context, id int64, email string, token []byte) error {
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "UPDATE accounts SET pending_email=$2 WHERE id=$1 AND disabled_at IS NULL", id, email); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO account_links VALUES ($1,'verify',$2,now()+interval '24 hours')
			ON CONFLICT (account_id,purpose) DO UPDATE SET token_hash=EXCLUDED.token_hash, expires_at=EXCLUDED.expires_at`, id, token)
		return err
	})
}

func (s Accounts) RemoveEmail(ctx context.Context, id int64) (Account, error) {
	var account Account
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if err := account.scan(tx.QueryRow(ctx, "UPDATE accounts SET email=NULL,pending_email=NULL,reminder_at=NULL WHERE id=$1 RETURNING "+accountFields, id)); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "DELETE FROM account_links WHERE account_id=$1", id)
		return err
	})
	return account, err
}

func (s Accounts) BeginReset(ctx context.Context, email string, token []byte) error {
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		var id int64
		if err := tx.QueryRow(ctx, "SELECT id FROM accounts WHERE email=$1 AND disabled_at IS NULL FOR UPDATE", email).Scan(&id); err != nil {
			return err
		}
		result, err := tx.Exec(ctx, `INSERT INTO account_links VALUES ($1,'reset',$2,now()+interval '30 minutes')
			ON CONFLICT (account_id,purpose) DO UPDATE SET token_hash=EXCLUDED.token_hash, expires_at=EXCLUDED.expires_at
			WHERE account_links.expires_at < now()+interval '29 minutes'`, id, token)
		if err == nil && result.RowsAffected() == 0 {
			return pgx.ErrNoRows
		}
		return err
	})
}

func (s Accounts) UseLink(ctx context.Context, token []byte, purpose string, password []byte) error {
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		var id int64
		if err := tx.QueryRow(ctx, `SELECT a.id FROM account_links l JOIN accounts a ON a.id=l.account_id
			WHERE l.token_hash=$1 AND l.purpose=$2 AND l.expires_at>now() AND a.disabled_at IS NULL FOR UPDATE OF a`,
			token, purpose).Scan(&id); err != nil {
			return err
		}
		result, err := tx.Exec(ctx, "DELETE FROM account_links WHERE account_id=$1 AND token_hash=$2 AND purpose=$3 AND expires_at>now()", id, token, purpose)
		if err != nil {
			return err
		}
		if result.RowsAffected() == 0 {
			return pgx.ErrNoRows
		}
		if purpose == "verify" {
			if _, err = tx.Exec(ctx, "UPDATE accounts SET email=pending_email,pending_email=NULL WHERE id=$1", id); err != nil {
				return accountConflict(err)
			}
			_, err = tx.Exec(ctx, "DELETE FROM account_links WHERE account_id=$1 AND purpose='reset'", id)
			return err
		}
		if _, err = tx.Exec(ctx, "UPDATE accounts SET password_hash=$2 WHERE id=$1", id, password); err != nil {
			return err
		}
		return revokeCredentials(ctx, tx, id, nil)
	})
}

func (s Accounts) SetReminder(ctx context.Context, id int64, enabled bool) (Account, error) {
	var account Account
	err := account.scan(s.DB.QueryRow(ctx, `UPDATE accounts SET reminder_at=CASE WHEN $2 THEN COALESCE(reminder_at,now()+interval '168 hours') END
		WHERE id=$1 AND disabled_at IS NULL AND (NOT $2 OR email IS NOT NULL) RETURNING `+accountFields, id, enabled))
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrEmailRequired
	}
	return account, err
}

func (s Accounts) ClaimReminder(ctx context.Context) (id int64, email string, lease time.Time, err error) {
	err = s.DB.QueryRow(ctx, `WITH due AS (SELECT id FROM accounts WHERE reminder_at <= now() AND disabled_at IS NULL
		AND email IS NOT NULL ORDER BY reminder_at,id LIMIT 1 FOR UPDATE SKIP LOCKED)
		UPDATE accounts a SET reminder_at=now()+interval '15 minutes' FROM due WHERE a.id=due.id
		RETURNING a.id,a.email,a.reminder_at`).Scan(&id, &email, &lease)
	return
}

func (s Accounts) FinishReminder(ctx context.Context, id int64, lease time.Time) error {
	_, err := s.DB.Exec(ctx, "UPDATE accounts SET reminder_at=now()+interval '168 hours' WHERE id=$1 AND reminder_at=$2", id, lease)
	return err
}
