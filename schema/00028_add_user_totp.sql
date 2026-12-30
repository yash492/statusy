-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS user_totp (
    user_id INT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    secret TEXT NOT NULL,
    confirmed BOOLEAN NOT NULL DEFAULT false,
    last_step BIGINT NOT NULL DEFAULT 0 -- a code at or before this step is refused
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS user_totp;
-- +goose StatementEnd
