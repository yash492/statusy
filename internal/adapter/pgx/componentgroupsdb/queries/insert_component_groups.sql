-- An insert that ends in ON CONFLICT still uses up an ID, and every scrape saves everything again.
-- So update first, and insert only what is new.
WITH updated AS (
  UPDATE component_groups
  SET
    name = @name::text
  WHERE service_id = @service_id::int AND provider_id = @provider_id::text
  RETURNING id, name, provider_id, service_id, created_at, updated_at, deleted_at
), inserted AS (
  INSERT INTO component_groups (
    name,
    provider_id,
    service_id
  )
  SELECT
    @name::text,
    @provider_id::text,
    @service_id::int
  WHERE NOT EXISTS (SELECT 1 FROM updated)
  ON CONFLICT (service_id, provider_id) DO UPDATE
  SET
    name = EXCLUDED.name
  RETURNING id, name, provider_id, service_id, created_at, updated_at, deleted_at
)
SELECT * FROM updated
UNION ALL
SELECT * FROM inserted;
