-- +goose Up
-- +goose StatementBegin
CREATE INDEX IF NOT EXISTS incident_updates_incident_idx ON incident_updates (incident_id, status_time);
CREATE INDEX IF NOT EXISTS incidents_service_created_idx ON incidents (service_id, provider_created_at);
CREATE INDEX IF NOT EXISTS scheduled_maintenance_updates_maintenance_idx ON scheduled_maintenance_updates (scheduled_maintenance_id, status_time);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS scheduled_maintenance_updates_maintenance_idx;
DROP INDEX IF EXISTS incidents_service_created_idx;
DROP INDEX IF EXISTS incident_updates_incident_idx;
-- +goose StatementEnd
