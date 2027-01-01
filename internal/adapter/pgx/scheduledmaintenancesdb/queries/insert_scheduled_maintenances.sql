-- An insert that ends in ON CONFLICT still uses up an ID, and every scrape saves everything again.
-- So update first, and insert only what is new.
WITH updated AS (
  UPDATE scheduled_maintenances
  SET
    title = @title::text,
    link = @link::text,
    provider_impact = @provider_impact::text,
    impact = @impact::text,
    starts_at = @starts_at::timestamptz,
    ends_at = @ends_at::timestamptz,
    components_unmatched = @components_unmatched::boolean,
    updated_at = NOW()
  WHERE service_id = @service_id::int AND provider_id = @provider_id::text
  RETURNING id, title, link, provider_impact, impact, starts_at, ends_at, service_id, provider_id, provider_created_at, created_at, updated_at, deleted_at
), inserted AS (
  INSERT INTO scheduled_maintenances (
    title,
    link,
    provider_impact,
    impact,
    starts_at,
    ends_at,
    service_id,
    provider_id,
    provider_created_at,
    components_unmatched
  )
  SELECT
    @title::text,
    @link::text,
    @provider_impact::text,
    @impact::text,
    @starts_at::timestamptz,
    @ends_at::timestamptz,
    @service_id::int,
    @provider_id::text,
    @provider_created_at::timestamptz,
    @components_unmatched::boolean
  WHERE NOT EXISTS (SELECT 1 FROM updated)
  ON CONFLICT (service_id, provider_id) DO UPDATE
  SET
    title = EXCLUDED.title,
    link = EXCLUDED.link,
    provider_impact = EXCLUDED.provider_impact,
    impact = EXCLUDED.impact,
    starts_at = EXCLUDED.starts_at,
    ends_at = EXCLUDED.ends_at,
    components_unmatched = EXCLUDED.components_unmatched,
    updated_at = NOW()
  RETURNING id, title, link, provider_impact, impact, starts_at, ends_at, service_id, provider_id, provider_created_at, created_at, updated_at, deleted_at
)
SELECT * FROM updated
UNION ALL
SELECT * FROM inserted;
