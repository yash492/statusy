INSERT INTO incidents (
  title,
  link,
  provider_impact,
  impact,
  service_id,
  provider_id,
  provider_created_at,
  severity
) VALUES (
  @title,
  @link,
  @provider_impact,
  @impact,
  @service_id,
  @provider_id,
  @provider_created_at,
  @severity
)
ON CONFLICT (provider_id) DO UPDATE
SET
  title = EXCLUDED.title,
  link = EXCLUDED.link,
  provider_impact = EXCLUDED.provider_impact,
  impact = EXCLUDED.impact,
  severity = EXCLUDED.severity,
  updated_at = NOW()
RETURNING id, title, link, provider_impact, impact, service_id, provider_id, provider_created_at, is_resolved, created_at, updated_at, deleted_at;