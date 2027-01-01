-- An insert that ends in ON CONFLICT still uses up an ID, and every scrape saves everything again.
-- So only insert what is new, and write a row that exists only when the provider has edited it.
-- Rows that exist are not returned, so an edit does not alert again.
WITH edited AS (
  UPDATE scheduled_maintenance_updates
  SET
    description = @description::text,
    provider_status = @provider_status::text,
    status = @status::text,
    status_time = @status_time::timestamptz,
    updated_at = NOW()
  WHERE scheduled_maintenance_id = @scheduled_maintenance_id::int AND provider_id = @provider_id::text
    AND (description, provider_status, status, status_time)
      IS DISTINCT FROM (@description::text, @provider_status::text, @status::text, @status_time::timestamptz)
)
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
WHERE NOT EXISTS (SELECT 1 FROM scheduled_maintenance_updates WHERE scheduled_maintenance_id = @scheduled_maintenance_id::int AND provider_id = @provider_id::text)
ON CONFLICT (scheduled_maintenance_id, provider_id) DO NOTHING
RETURNING id, scheduled_maintenance_id, description, provider_id, provider_status, status, status_time, created_at, updated_at, deleted_at;
