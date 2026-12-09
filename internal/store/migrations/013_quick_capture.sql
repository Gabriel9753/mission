ALTER TABLE accounts ADD COLUMN capture_key uuid NOT NULL DEFAULT gen_random_uuid() UNIQUE;

CREATE TABLE quick_capture_receipts (
    account_id bigint NOT NULL REFERENCES accounts ON DELETE CASCADE,
    request_key uuid NOT NULL,
    kind text NOT NULL CHECK (kind IN ('idea', 'task')),
    entry_id bigint NOT NULL,
    PRIMARY KEY (account_id, request_key)
);
