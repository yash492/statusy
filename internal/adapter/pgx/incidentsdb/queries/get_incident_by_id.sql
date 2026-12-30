SELECT
  i.id,
  i.title,
  COALESCE((
    SELECT u.status FROM incident_updates u
    WHERE u.incident_id = i.id AND u.deleted_at IS NULL
    ORDER BY u.status_time DESC, u.id DESC
    LIMIT 1
  ), '') AS status,
  i.impact,
  i.link,
  i.provider_created_at,
  r.resolved_at,
  s.id AS service_id,
  s.name AS service_name,
  s.slug AS service_slug
FROM incidents i
JOIN services s ON s.id = i.service_id AND s.deleted_at IS NULL
LEFT JOIN LATERAL (
  -- The first of the trailing resolved updates: a later postmortem does not move it.
  SELECT MIN(u.status_time) AS resolved_at
  FROM incident_updates u
  WHERE u.incident_id = i.id
    AND i.is_resolved
    AND u.deleted_at IS NULL
    AND u.status IN ('resolved', 'postmortem')
    AND u.status_time >= COALESCE((
      SELECT MAX(o.status_time)
      FROM incident_updates o
      WHERE o.incident_id = i.id AND o.deleted_at IS NULL AND o.status NOT IN ('resolved', 'postmortem')
    ), '-infinity')
) r ON true
WHERE i.id = @id::bigint AND i.deleted_at IS NULL;
