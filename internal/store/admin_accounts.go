package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

var ErrAdminChange = errors.New("administrator cannot change their own access")

type ManagedAccount struct {
	ID              int64      `json:"id"`
	Username        string     `json:"username"`
	DisplayName     string     `json:"displayName"`
	Email           *string    `json:"email"`
	PendingEmail    *string    `json:"pendingEmail"`
	Admin           bool       `json:"admin"`
	Disabled        bool       `json:"disabled"`
	CreatedAt       time.Time  `json:"createdAt"`
	LastLoginAt     *time.Time `json:"lastLoginAt"`
	Self            bool       `json:"self"`
	WebSessions     int64      `json:"webSessions"`
	ClipperSessions int64      `json:"clipperSessions"`
	IdentityIssuers []string   `json:"identityIssuers"`
}

func (s Accounts) ListManaged(ctx context.Context, actor int64) ([]ManagedAccount, error) {
	rows, err := s.DB.Query(ctx, `SELECT a.id, a.username, a.display_name, a.email, a.pending_email,
		a.is_admin, a.disabled_at IS NOT NULL, a.created_at, a.last_login_at, a.id=$1,
		active.web, active.clipper, ARRAY(SELECT issuer FROM account_identities WHERE account_id=a.id ORDER BY issuer)
		FROM accounts a LEFT JOIN LATERAL (
			SELECT count(*) FILTER (WHERE scope='web') AS web, count(*) FILTER (WHERE scope='clipper') AS clipper
			FROM sessions WHERE account_id=a.id AND expires_at>now() AND a.disabled_at IS NULL
		) active ON true ORDER BY a.username`, actor)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[ManagedAccount])
}

func (s Accounts) withAdmin(ctx context.Context, actor int64, change func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(704932819)"); err != nil {
			return err
		}
		var valid bool
		if err := tx.QueryRow(ctx, "SELECT true FROM accounts WHERE id=$1 AND is_admin AND disabled_at IS NULL", actor).Scan(&valid); err != nil {
			return err
		}
		return change(tx)
	})
}

func (s Accounts) CreateManaged(ctx context.Context, actor int64, username, name string, admin bool, password []byte) error {
	return s.withAdmin(ctx, actor, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "INSERT INTO accounts (username,display_name,is_admin,password_hash) VALUES ($1,$2,$3,$4)", username, name, admin, password)
		return accountConflict(err)
	})
}

func (s Accounts) UpdateManaged(ctx context.Context, actor, id int64, username, name string, admin, disabled bool, password []byte) error {
	return s.withAdmin(ctx, actor, func(tx pgx.Tx) error {
		if actor == id && (disabled || !admin || password != nil) {
			return ErrAdminChange
		}
		if disabled {
			if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(704932820)"); err != nil {
				return err
			}
		}
		var changed bool
		err := tx.QueryRow(ctx, `SELECT (disabled_at IS NOT NULL) <> $2 OR is_admin <> $3 FROM accounts WHERE id=$1 FOR UPDATE`, id, disabled, admin).Scan(&changed)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE accounts SET username=$2, display_name=$3, is_admin=$4,
			disabled_at=CASE WHEN $5 THEN COALESCE(disabled_at,now()) END,
			password_hash=COALESCE($6,password_hash) WHERE id=$1`, id, username, name, admin, disabled, password)
		if err != nil {
			return accountConflict(err)
		}
		if disabled {
			if _, err = tx.Exec(ctx, `UPDATE time_entries SET ended_at=GREATEST(clock_timestamp(),started_at+interval '1 microsecond')
				WHERE account_id=$1 AND ended_at IS NULL`, id); err != nil {
				return err
			}
		}
		if changed || password != nil {
			return revokeCredentials(ctx, tx, id, nil)
		}
		return nil
	})
}

func (s Accounts) RevokeManagedSessions(ctx context.Context, actor, id int64, current []byte) error {
	return s.withAdmin(ctx, actor, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, "SELECT true FROM accounts WHERE id=$1 FOR UPDATE", id).Scan(&exists); err != nil {
			return err
		}
		if id != actor {
			current = nil
		}
		return deleteSessions(ctx, tx, id, current)
	})
}
