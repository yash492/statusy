SELECT
  i.id,
  i.title,
  COALESCE((
    SELECT u.status FROM scheduled_maintenance_updates u
    WHERE u.scheduled_maintenance_id = i.id AND u.deleted_at IS NULL
    ORDER BY u.status_time DESC, u.id DESC
    LIMIT 1
  ), '') AS status,
  i.impact,
  i.link,
  i.provider_created_at,
  i.starts_at,
  i.ends_at,
  s.id AS service_id,
  s.name AS service_name,
  s.slug AS service_slug
FROM scheduled_maintenances i
JOIN services s ON s.id = i.service_id AND s.deleted_at IS NULL
WHERE i.id = @id::bigint AND i.deleted_at IS NULL;
