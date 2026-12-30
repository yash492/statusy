-- +goose Up
-- +goose StatementBegin
ALTER TABLE users
    ADD COLUMN type TEXT NOT NULL DEFAULT 'user' CHECK (type IN ('user', 'api')),
    ADD COLUMN token_hash TEXT UNIQUE, -- SHA-256 of an API user's token
    ALTER COLUMN email DROP NOT NULL,  -- API users have none
    ADD CONSTRAINT users_email_check CHECK (type = 'api' OR email IS NOT NULL);

CREATE TABLE IF NOT EXISTS user_totp (
    user_id INT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    secret TEXT NOT NULL,
    confirmed BOOLEAN NOT NULL DEFAULT false,
    last_step BIGINT NOT NULL DEFAULT 0 -- a code at or before this step is refused
);

CREATE TABLE IF NOT EXISTS passkeys (
    id SERIAL PRIMARY KEY,
    user_id INT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    credential_id BYTEA NOT NULL UNIQUE,
    credential JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_used_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS passkeys_user_id_idx ON passkeys (user_id);

CREATE TABLE IF NOT EXISTS settings (
    key TEXT PRIMARY KEY,
    value JSONB NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS settings;
DROP TABLE IF EXISTS passkeys;
DROP TABLE IF EXISTS user_totp;
-- API users cannot exist without these columns.
DELETE FROM users WHERE type = 'api';
ALTER TABLE users
    DROP CONSTRAINT users_email_check,
    ALTER COLUMN email SET NOT NULL,
    DROP COLUMN token_hash,
    DROP COLUMN type;
-- +goose StatementEnd
