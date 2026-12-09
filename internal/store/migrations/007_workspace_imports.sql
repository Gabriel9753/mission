CREATE TABLE workspace_imports (
    account_id bigint REFERENCES accounts ON DELETE CASCADE,
    content_hash bytea NOT NULL,
    PRIMARY KEY (account_id, content_hash)
);
