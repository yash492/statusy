-- An insert that ends in ON CONFLICT still uses up an ID, and every scrape saves everything again.
-- So update first, and insert only what is new.
WITH updated AS (
  UPDATE scheduled_maintenance_components
  SET
    updated_at = NOW()
  WHERE scheduled_maintenance_id = @scheduled_maintenance_id::int AND component_id = @component_id::int
  RETURNING id, scheduled_maintenance_id, component_id, created_at, updated_at, deleted_at
), inserted AS (
  INSERT INTO scheduled_maintenance_components (
    scheduled_maintenance_id,
    component_id
  )
  SELECT
    @scheduled_maintenance_id::int,
    @component_id::int
  WHERE NOT EXISTS (SELECT 1 FROM updated)
  ON CONFLICT (scheduled_maintenance_id, component_id) DO UPDATE
  SET
    updated_at = NOW()
  RETURNING id, scheduled_maintenance_id, component_id, created_at, updated_at, deleted_at
)
SELECT * FROM updated
UNION ALL
SELECT * FROM inserted;
