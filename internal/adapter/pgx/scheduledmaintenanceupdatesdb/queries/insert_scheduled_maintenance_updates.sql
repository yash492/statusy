-- An insert that ends in ON CONFLICT still uses up an ID, and every scrape saves everything again.
-- So only insert what is new. Rows that exist are not returned.
INSERT INTO scheduled_maintenance_updates (
  scheduled_maintenance_id,
  description,
  provider_id,
  provider_status,
  status,
  status_time
)
SELECT
  @scheduled_maintenance_id::int,
  @description::text,
  @provider_id::text,
  @provider_status::text,
  @status::text,
  @status_time::timestamptz
WHERE NOT EXISTS (SELECT 1 FROM scheduled_maintenance_updates WHERE provider_id = @provider_id::text)
ON CONFLICT (provider_id) DO NOTHING
RETURNING id, scheduled_maintenance_id, description, provider_id, provider_status, status, status_time, created_at, updated_at, deleted_at;
