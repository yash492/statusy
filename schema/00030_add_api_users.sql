-- +goose Up
-- +goose StatementBegin
ALTER TABLE users
    ADD COLUMN type TEXT NOT NULL DEFAULT 'user' CHECK (type IN ('user', 'api')),
    ADD COLUMN token_hash TEXT UNIQUE, -- SHA-256 of an API user's token
    ALTER COLUMN email DROP NOT NULL,  -- API users have none
    ADD CONSTRAINT users_email_check CHECK (type = 'api' OR email IS NOT NULL);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
-- API users cannot exist without these columns.
DELETE FROM users WHERE type = 'api';
ALTER TABLE users
    DROP CONSTRAINT users_email_check,
    ALTER COLUMN email SET NOT NULL,
    DROP COLUMN token_hash,
    DROP COLUMN type;
-- +goose StatementEnd
