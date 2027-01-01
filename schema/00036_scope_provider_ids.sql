-- +goose Up
-- +goose StatementBegin
-- A provider ID comes from a status page, so it only identifies a row within its service, or an
-- update within its event. Otherwise one page could rewrite what was read from another.
CREATE UNIQUE INDEX components_service_provider_id_idx ON components (service_id, provider_id);
CREATE UNIQUE INDEX component_groups_service_provider_id_idx ON component_groups (service_id, provider_id);
CREATE UNIQUE INDEX incidents_service_provider_id_idx ON incidents (service_id, provider_id);
CREATE UNIQUE INDEX incident_updates_incident_provider_id_idx ON incident_updates (incident_id, provider_id);
CREATE UNIQUE INDEX scheduled_maintenances_service_provider_id_idx ON scheduled_maintenances (service_id, provider_id);
CREATE UNIQUE INDEX scheduled_maintenance_updates_event_provider_id_idx ON scheduled_maintenance_updates (scheduled_maintenance_id, provider_id);

DROP INDEX components_provider_id_idx;
DROP INDEX component_groups_provider_id_idx;
DROP INDEX incidents_provider_id_idx;
DROP INDEX incident_updates_provider_id_idx;
DROP INDEX scheduled_maintenance_provider_id_idx;
DROP INDEX scheduled_maintenance_updates_provider_id_idx;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
-- Fails if two services have since stored the same provider ID.
CREATE UNIQUE INDEX components_provider_id_idx ON components (provider_id);
CREATE UNIQUE INDEX component_groups_provider_id_idx ON component_groups (provider_id);
CREATE UNIQUE INDEX incidents_provider_id_idx ON incidents (provider_id);
CREATE UNIQUE INDEX incident_updates_provider_id_idx ON incident_updates (provider_id);
CREATE UNIQUE INDEX scheduled_maintenance_provider_id_idx ON scheduled_maintenances (provider_id);
CREATE UNIQUE INDEX scheduled_maintenance_updates_provider_id_idx ON scheduled_maintenance_updates (provider_id);

DROP INDEX components_service_provider_id_idx;
DROP INDEX component_groups_service_provider_id_idx;
DROP INDEX incidents_service_provider_id_idx;
DROP INDEX incident_updates_incident_provider_id_idx;
DROP INDEX scheduled_maintenances_service_provider_id_idx;
DROP INDEX scheduled_maintenance_updates_event_provider_id_idx;
-- +goose StatementEnd
