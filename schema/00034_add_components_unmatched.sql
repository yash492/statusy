-- +goose Up
-- +goose StatementBegin
-- Set when the provider lists affected components and none of them is known. Such an incident
-- concerns only views of the whole service. One that lists none concerns every view.
ALTER TABLE incidents ADD COLUMN components_unmatched BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE scheduled_maintenances ADD COLUMN components_unmatched BOOLEAN NOT NULL DEFAULT false;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE scheduled_maintenances DROP COLUMN components_unmatched;
ALTER TABLE incidents DROP COLUMN components_unmatched;
-- +goose StatementEnd
