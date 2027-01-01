-- An insert that ends in ON CONFLICT still uses up an ID, and every scrape saves everything again.
-- So update first, and insert only what is new.
WITH updated AS (
  UPDATE components
  SET
    name = @name::text,
    component_group_id = @component_group_id::int
  WHERE service_id = @service_id::int AND provider_id = @provider_id::text
  RETURNING id, name, provider_id, service_id, component_group_id, created_at, updated_at, deleted_at
), inserted AS (
  INSERT INTO components (
    name,
    provider_id,
    service_id,
    component_group_id
  )
  SELECT
    @name::text,
    @provider_id::text,
    @service_id::int,
    @component_group_id::int
  WHERE NOT EXISTS (SELECT 1 FROM updated)
  ON CONFLICT (service_id, provider_id) DO UPDATE
  SET
    name = EXCLUDED.name,
    component_group_id = EXCLUDED.component_group_id
  RETURNING id, name, provider_id, service_id, component_group_id, created_at, updated_at, deleted_at
)
SELECT * FROM updated
UNION ALL
SELECT * FROM inserted;
