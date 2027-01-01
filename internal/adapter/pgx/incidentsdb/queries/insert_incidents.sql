-- An insert that ends in ON CONFLICT still uses up an ID, and every scrape saves everything again.
-- So update first, and insert only what is new.
WITH updated AS (
  UPDATE incidents
  SET
    title = @title::text,
    link = @link::text,
    provider_impact = @provider_impact::text,
    impact = @impact::text,
    severity = @severity::text,
    provider_created_at = @provider_created_at::timestamptz,
    components_unmatched = @components_unmatched::boolean,
    updated_at = NOW()
  WHERE service_id = @service_id::int AND provider_id = @provider_id::text
  RETURNING id, title, link, provider_impact, impact, service_id, provider_id, provider_created_at, is_resolved, created_at, updated_at, deleted_at
), inserted AS (
  INSERT INTO incidents (
    title,
    link,
    provider_impact,
    impact,
    service_id,
    provider_id,
    provider_created_at,
    severity,
    components_unmatched
  )
  SELECT
    @title::text,
    @link::text,
    @provider_impact::text,
    @impact::text,
    @service_id::int,
    @provider_id::text,
    @provider_created_at::timestamptz,
    @severity::text,
    @components_unmatched::boolean
  WHERE NOT EXISTS (SELECT 1 FROM updated)
  ON CONFLICT (service_id, provider_id) DO UPDATE
  SET
    title = EXCLUDED.title,
    link = EXCLUDED.link,
    provider_impact = EXCLUDED.provider_impact,
    impact = EXCLUDED.impact,
    severity = EXCLUDED.severity,
    provider_created_at = EXCLUDED.provider_created_at,
    components_unmatched = EXCLUDED.components_unmatched,
    updated_at = NOW()
  RETURNING id, title, link, provider_impact, impact, service_id, provider_id, provider_created_at, is_resolved, created_at, updated_at, deleted_at
)
SELECT * FROM updated
UNION ALL
SELECT * FROM inserted;
