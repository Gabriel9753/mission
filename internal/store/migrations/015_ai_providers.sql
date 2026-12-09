ALTER TABLE openrouter_settings RENAME TO ai_settings;
ALTER TABLE ai_settings
    ADD COLUMN summary_provider text NOT NULL DEFAULT 'openrouter' CHECK (summary_provider IN ('openrouter', 'google', 'openai', 'ollama')),
    ADD COLUMN embedding_provider text NOT NULL DEFAULT 'openrouter' CHECK (embedding_provider IN ('openrouter', 'google', 'openai', 'ollama'));

CREATE TABLE ai_credentials (
    account_id bigint NOT NULL REFERENCES accounts ON DELETE CASCADE,
    provider text NOT NULL CHECK (provider IN ('openrouter', 'google', 'openai')),
    api_key text NOT NULL CHECK (api_key <> ''),
    PRIMARY KEY (account_id, provider)
);

INSERT INTO ai_credentials (account_id, provider, api_key)
SELECT account_id, 'openrouter', api_key FROM ai_settings WHERE api_key <> '';
ALTER TABLE ai_settings DROP COLUMN api_key;

ALTER TABLE idea_links ADD COLUMN summary_provider text NOT NULL DEFAULT 'openrouter';
ALTER TABLE idea_files ADD COLUMN summary_provider text NOT NULL DEFAULT 'openrouter';
