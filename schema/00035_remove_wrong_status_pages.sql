-- +goose Up
-- +goose StatementBegin
-- Services whose status page is abandoned or belongs to another company are no longer collected.
-- Circle moves to another company's page, so it keeps its place in views but loses what was read.
CREATE TEMPORARY TABLE removed_services ON COMMIT DROP AS
SELECT id FROM services WHERE slug IN ('crisp', 'brave', 'n8n', 'elasticemail', 'sofi', 'robinhood', 'telekom', 'velocity');

CREATE TEMPORARY TABLE cleared_services ON COMMIT DROP AS
SELECT id FROM removed_services
UNION
SELECT id FROM services WHERE slug = 'circle';

DELETE FROM notification_deliveries
WHERE (alert_type = 'incident' AND alert_id IN (SELECT id FROM incidents WHERE service_id IN (SELECT id FROM cleared_services)))
   OR (alert_type = 'scheduled_maintenance' AND alert_id IN (SELECT id FROM scheduled_maintenances WHERE service_id IN (SELECT id FROM cleared_services)));

DELETE FROM incident_components WHERE incident_id IN (SELECT id FROM incidents WHERE service_id IN (SELECT id FROM cleared_services));
DELETE FROM incident_updates WHERE incident_id IN (SELECT id FROM incidents WHERE service_id IN (SELECT id FROM cleared_services));
DELETE FROM incidents WHERE service_id IN (SELECT id FROM cleared_services);

DELETE FROM scheduled_maintenance_components WHERE scheduled_maintenance_id IN (SELECT id FROM scheduled_maintenances WHERE service_id IN (SELECT id FROM cleared_services));
DELETE FROM scheduled_maintenance_updates WHERE scheduled_maintenance_id IN (SELECT id FROM scheduled_maintenances WHERE service_id IN (SELECT id FROM cleared_services));
DELETE FROM scheduled_maintenances WHERE service_id IN (SELECT id FROM cleared_services);

DELETE FROM components WHERE service_id IN (SELECT id FROM cleared_services);
DELETE FROM component_groups WHERE service_id IN (SELECT id FROM cleared_services);

-- View entries and their component selections go with the service.
DELETE FROM services WHERE id IN (SELECT id FROM removed_services);
-- +goose StatementEnd

-- +goose Down
-- The deleted rows cannot be restored.
