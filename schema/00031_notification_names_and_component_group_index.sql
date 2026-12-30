-- +goose Up
-- +goose StatementBegin
-- Deleted notifications no longer hold on to their name.
ALTER TABLE view_notifications DROP CONSTRAINT uq_view_notifications_view_id_name;
CREATE UNIQUE INDEX view_notifications_view_id_name_idx ON view_notifications (view_id, name) WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS components_component_group_idx ON components (component_group_id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS components_component_group_idx;
DROP INDEX view_notifications_view_id_name_idx;
-- Fails if a deleted notification shares its name with a later one.
ALTER TABLE view_notifications ADD CONSTRAINT uq_view_notifications_view_id_name UNIQUE (view_id, name);
-- +goose StatementEnd
