-- +goose Up
-- +goose StatementBegin
-- How much an incident counts in status and uptime: 'minor' does not lower uptime, 'major' counts
-- for the component groups it affects. NULL, for providers without a clear scale, counts in full.
ALTER TABLE incidents ADD COLUMN severity TEXT CHECK (severity IN ('minor', 'major'));
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE incidents DROP COLUMN severity;
-- +goose StatementEnd
