-- +goose Up
-- +goose StatementBegin
-- When a component recovered while its incident went on. NULL while it is affected.
ALTER TABLE incident_components ADD COLUMN recovered_at TIMESTAMPTZ;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE incident_components DROP COLUMN recovered_at;
-- +goose StatementEnd
