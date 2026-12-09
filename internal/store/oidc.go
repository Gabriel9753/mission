package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

func (s Accounts) LinkOIDC(ctx context.Context, username, issuer, subject string) error {
	result, err := s.DB.Exec(ctx, `
		INSERT INTO account_identities AS linked (issuer, subject, account_id)
		SELECT $2, $3, id FROM accounts WHERE username = $1 AND disabled_at IS NULL
		ON CONFLICT (issuer, subject) DO UPDATE SET account_id = EXCLUDED.account_id
		WHERE linked.account_id = EXCLUDED.account_id
	`, username, issuer, subject)
	var conflict *pgconn.PgError
	if errors.As(err, &conflict) && conflict.Code == "23505" || err == nil && result.RowsAffected() == 0 {
		return errors.New("Konto fehlt, ist gesperrt oder eine andere OIDC-Verknüpfung besteht bereits")
	}
	return err
}

func (s Accounts) SignInOIDC(ctx context.Context, issuer, subject string, sessionHash []byte) error {
	var accountID int64
	return s.DB.QueryRow(ctx, `
		WITH account AS (
			UPDATE accounts SET last_login_at = greatest(last_login_at, statement_timestamp())
			WHERE disabled_at IS NULL AND id = (
				SELECT account_id FROM account_identities WHERE issuer = $1 AND subject = $2
			)
			RETURNING id
		)
		INSERT INTO sessions (account_id, token_hash, expires_at, scope)
		SELECT id, $3, now() + interval '720 hours', 'web' FROM account
		RETURNING account_id
	`, issuer, subject, sessionHash).Scan(&accountID)
}
