ALTER TABLE tasks ADD COLUMN created_at timestamptz;
ALTER TABLE tasks ALTER COLUMN created_at SET DEFAULT now();

ALTER TABLE accounts ADD COLUMN display_name text NOT NULL DEFAULT '' CHECK (length(display_name) <= 80);
ALTER TABLE accounts ADD COLUMN email text UNIQUE;
ALTER TABLE accounts ADD COLUMN pending_email text;
ALTER TABLE accounts ADD COLUMN avatar bytea;
ALTER TABLE accounts ADD COLUMN avatar_version bigint NOT NULL DEFAULT 0;
ALTER TABLE accounts ADD COLUMN disabled_at timestamptz;
ALTER TABLE accounts ADD COLUMN reminder_at timestamptz;
ALTER TABLE invitations ADD COLUMN email text;

CREATE TABLE account_links (
    account_id bigint NOT NULL REFERENCES accounts ON DELETE CASCADE,
    purpose text NOT NULL CHECK (purpose IN ('verify', 'reset')),
    token_hash bytea NOT NULL UNIQUE,
    expires_at timestamptz NOT NULL,
    PRIMARY KEY (account_id, purpose)
);
CREATE INDEX accounts_due_reminders ON accounts (reminder_at) WHERE reminder_at IS NOT NULL;
