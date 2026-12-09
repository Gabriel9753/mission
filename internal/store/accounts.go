package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrUsernameTaken         = errors.New("username is already taken")
	ErrInvalidInvite         = errors.New("invitation is invalid or expired")
	ErrAdminExists           = errors.New("initial administrator already exists")
	ErrUnavailableCollection = errors.New("idea collection is unavailable")
)

type Account struct {
	ID                    int64         `json:"-"`
	Username              string        `json:"username"`
	Admin                 bool          `json:"admin"`
	Timezone              string        `json:"timezone"`
	Theme                 string        `json:"theme"`
	Language              string        `json:"language"`
	Palette               string        `json:"palette"`
	Font                  string        `json:"font"`
	FocusTree             bool          `json:"focusTree"`
	FocusStation          string        `json:"focusStation"`
	FocusVolume           int           `json:"focusVolume"`
	FocusModules          []FocusModule `json:"focusModules"`
	DisplayName           string        `json:"displayName"`
	Email                 *string       `json:"email"`
	PendingEmail          *string       `json:"pendingEmail"`
	AvatarVersion         int64         `json:"avatarVersion"`
	WeeklyReminder        bool          `json:"weeklyReminder"`
	CaptureKey            string        `json:"captureKey"`
	SkipIdeaDeleteConfirm bool          `json:"skipIdeaDeleteConfirm"`
	ShareCollectionID     *int64        `json:"shareCollectionId"`
}

type Preferences struct {
	Timezone              *string        `json:"timezone"`
	Theme                 *string        `json:"theme"`
	Language              *string        `json:"language"`
	Palette               *string        `json:"palette"`
	Font                  *string        `json:"font"`
	FocusTree             *bool          `json:"focusTree"`
	FocusStation          *string        `json:"focusStation"`
	FocusVolume           *int           `json:"focusVolume"`
	FocusModules          *[]FocusModule `json:"focusModules"`
	SkipIdeaDeleteConfirm *bool          `json:"skipIdeaDeleteConfirm"`
	ShareCollectionID     *int64         `json:"shareCollectionId"`
}

func (a *Account) scan(row pgx.Row) error {
	return row.Scan(&a.ID, &a.Username, &a.Admin, &a.Timezone, &a.Theme, &a.FocusTree, &a.FocusStation, &a.FocusVolume,
		&a.DisplayName, &a.Email, &a.PendingEmail, &a.AvatarVersion, &a.WeeklyReminder, &a.Language, &a.Palette, &a.Font, &a.CaptureKey, &a.FocusModules, &a.SkipIdeaDeleteConfirm, &a.ShareCollectionID)
}

const accountFields = "id, username, is_admin, timezone, theme, focus_tree, focus_station, focus_volume, display_name, email, pending_email, avatar_version, reminder_at IS NOT NULL AS weekly_reminder, language, palette, font, capture_key::text, focus_modules, skip_idea_delete_confirm, share_collection_id"

type Accounts struct {
	DB *pgxpool.Pool
}

func (s Accounts) PasswordHash(ctx context.Context, username string) ([]byte, error) {
	var hash []byte
	err := s.DB.QueryRow(ctx, "SELECT password_hash FROM accounts WHERE username = $1 AND disabled_at IS NULL", username).Scan(&hash)
	return hash, err
}

func (s Accounts) SignIn(ctx context.Context, username string, passwordHash, sessionHash []byte) (Account, error) {
	return s.signIn(ctx, username, passwordHash, sessionHash, "web")
}

func (s Accounts) SignInClipper(ctx context.Context, username string, passwordHash, sessionHash []byte) (Account, error) {
	return s.signIn(ctx, username, passwordHash, sessionHash, "clipper")
}

func (s Accounts) signIn(ctx context.Context, username string, passwordHash, sessionHash []byte, scope string) (Account, error) {
	var account Account
	// An update locks the account until the session is issued, so a concurrent
	// password reset can revoke every session authenticated with the old password.
	err := account.scan(s.DB.QueryRow(ctx, `
		WITH account AS (
			UPDATE accounts SET last_login_at = greatest(last_login_at, statement_timestamp())
			WHERE username = $1 AND password_hash = $2 AND disabled_at IS NULL
			RETURNING `+accountFields+`
		), session AS (
			INSERT INTO sessions (account_id, token_hash, expires_at, scope)
			SELECT id, $3, now() + interval '720 hours', $4 FROM account
			RETURNING account_id
		)
		SELECT account.* FROM account JOIN session ON account_id = id
	`, username, passwordHash, sessionHash, scope))
	return account, err
}

func (s Accounts) SessionAccount(ctx context.Context, sessionHash []byte) (Account, error) {
	var account Account
	err := account.scan(s.DB.QueryRow(ctx, `
		SELECT `+accountFields+`
		FROM sessions s JOIN accounts a ON a.id = s.account_id
		WHERE s.token_hash = $1 AND s.scope = 'web' AND s.expires_at > now() AND a.disabled_at IS NULL
	`, sessionHash))
	return account, err
}

func (s Accounts) DeleteSession(ctx context.Context, sessionHash []byte) error {
	_, err := s.DB.Exec(ctx, "DELETE FROM sessions WHERE token_hash = $1 AND scope = 'web'", sessionHash)
	return err
}

func (s Accounts) SetPreferences(ctx context.Context, id int64, input Preferences) (Account, error) {
	var account Account
	save := func(db interface {
		QueryRow(context.Context, string, ...any) pgx.Row
	}) error {
		return account.scan(db.QueryRow(ctx, `UPDATE accounts SET timezone = COALESCE($2, timezone), theme = COALESCE($3, theme),
		focus_tree = COALESCE($4, focus_tree), focus_station = COALESCE($5, focus_station), focus_volume = COALESCE($6, focus_volume),
		language = COALESCE($7, language), palette = COALESCE($8, palette), font = COALESCE($9, font),
		focus_modules = COALESCE($10::jsonb, focus_modules), skip_idea_delete_confirm = COALESCE($11, skip_idea_delete_confirm),
		share_collection_id = CASE WHEN $12::bigint IS NULL THEN share_collection_id ELSE NULLIF($12,0) END
		WHERE id = $1 AND disabled_at IS NULL AND (COALESCE($12::bigint,0)=0 OR EXISTS (
			SELECT 1 FROM accessible_idea_collections c WHERE c.account_id=$1 AND c.collection_id=$12 AND c.can_add
		)) RETURNING `+accountFields,
			id, input.Timezone, input.Theme, input.FocusTree, input.FocusStation, input.FocusVolume, input.Language, input.Palette, input.Font,
			input.FocusModules, input.SkipIdeaDeleteConfirm, input.ShareCollectionID))
	}
	if input.ShareCollectionID == nil {
		err := save(s.DB)
		return account, err
	}
	// Serialize destination changes with collection deletion, which also updates the account through the foreign key.
	err := (Planner{DB: s.DB}).write(ctx, func(tx pgx.Tx) error { return save(tx) })
	if errors.Is(err, pgx.ErrNoRows) {
		return Account{}, ErrUnavailableCollection
	}
	return account, err
}

func (s Accounts) CreateInvite(ctx context.Context, accountID int64, tokenHash []byte) error {
	result, err := s.DB.Exec(ctx, `
		INSERT INTO invitations (created_by, token_hash, expires_at)
		SELECT id, $2, now() + interval '168 hours' FROM accounts WHERE id = $1 AND disabled_at IS NULL AND is_admin
	`, accountID, tokenHash)
	if err == nil && result.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return err
}

func (s Accounts) AcceptInvite(ctx context.Context, username string, tokenHash, passwordHash, sessionHash []byte) (Account, error) {
	var account Account
	err := account.scan(s.DB.QueryRow(ctx, `
		WITH invite AS (
			UPDATE invitations SET used_at = now()
			WHERE token_hash = $1 AND used_at IS NULL AND expires_at > now()
			RETURNING email
		), account AS (
			INSERT INTO accounts (username, password_hash, email, last_login_at)
			SELECT $2, $3, email, now() FROM invite RETURNING `+accountFields+`
		), session AS (
			INSERT INTO sessions (account_id, token_hash, expires_at)
			SELECT id, $4, now() + interval '720 hours' FROM account
			RETURNING account_id
		)
		SELECT account.* FROM account JOIN session ON account_id = id
	`, tokenHash, username, passwordHash, sessionHash))
	if errors.Is(err, pgx.ErrNoRows) {
		return Account{}, ErrInvalidInvite
	}
	return account, accountConflict(err)
}

func accountConflict(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.ConstraintName {
		case "accounts_username_key":
			return ErrUsernameTaken
		case "accounts_email_key":
			return ErrEmailUsed
		}
	}
	return err
}

func (s Accounts) CreateAdmin(ctx context.Context, username string, hash []byte) error {
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(704932819)"); err != nil {
			return err
		}
		result, err := tx.Exec(ctx, `
			INSERT INTO accounts (username, password_hash, is_admin)
			SELECT $1, $2, true WHERE NOT EXISTS (SELECT 1 FROM accounts WHERE is_admin)
		`, username, hash)
		if err == nil && result.RowsAffected() == 0 {
			return ErrAdminExists
		}
		return accountConflict(err)
	})
}

func (s Accounts) HasAdmin(ctx context.Context) (bool, error) {
	var exists bool
	err := s.DB.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM accounts WHERE is_admin)").Scan(&exists)
	return exists, err
}

func (s Accounts) ResetPassword(ctx context.Context, username string, hash []byte) error {
	return s.resetPassword(ctx, username, hash, false)
}

func (s Accounts) ResetAdminPassword(ctx context.Context, username string, hash []byte) error {
	return s.resetPassword(ctx, username, hash, true)
}

func (s Accounts) resetPassword(ctx context.Context, username string, hash []byte, adminOnly bool) error {
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		var id int64
		err := tx.QueryRow(ctx, `UPDATE accounts SET password_hash = $2 WHERE username = $1
			AND (NOT $3::boolean OR is_admin AND disabled_at IS NULL) RETURNING id`, username, hash, adminOnly).Scan(&id)
		if err != nil {
			return err
		}
		return revokeCredentials(ctx, tx, id, nil)
	})
}
