WITH latest AS (
  SELECT m.id, MAX(u.status_time) AS updated_at
  FROM scheduled_maintenances m
  JOIN scheduled_maintenance_updates u ON u.scheduled_maintenance_id = m.id AND u.deleted_at IS NULL
  WHERE m.service_id = @service_id AND m.deleted_at IS NULL
  GROUP BY m.id
  ORDER BY updated_at DESC, m.id DESC
  LIMIT @limit
)
SELECT
  m.id,
  m.title,
  m.link,
  m.provider_created_at,
  m.starts_at,
  m.ends_at,
  (
    SELECT json_agg(
      json_build_object('status', u.status, 'description', u.description, 'status_time', u.status_time)
      ORDER BY u.status_time DESC, u.id DESC
    )
    FROM scheduled_maintenance_updates u
    WHERE u.scheduled_maintenance_id = m.id AND u.deleted_at IS NULL
  ) AS updates,
  ARRAY(
    SELECT c.name
    FROM scheduled_maintenance_components mc
    JOIN components c ON c.id = mc.component_id AND c.deleted_at IS NULL
    WHERE mc.scheduled_maintenance_id = m.id AND mc.deleted_at IS NULL
    ORDER BY c.name
  ) AS components
FROM latest l
JOIN scheduled_maintenances m ON m.id = l.id
ORDER BY l.updated_at DESC, m.id DESC;
