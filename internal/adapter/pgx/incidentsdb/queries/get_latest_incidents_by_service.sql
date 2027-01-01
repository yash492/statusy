WITH latest AS (
  SELECT i.id, MAX(u.status_time) AS updated_at
  FROM incidents i
  JOIN incident_updates u ON u.incident_id = i.id AND u.deleted_at IS NULL
  WHERE i.service_id = @service_id AND i.deleted_at IS NULL
  GROUP BY i.id
  ORDER BY updated_at DESC, i.id DESC
  LIMIT @limit
)
SELECT
  i.id,
  i.title,
  i.link,
  i.provider_created_at,
  (
    SELECT json_agg(
      json_build_object('status', u.status, 'description', u.description, 'status_time', u.status_time)
      ORDER BY u.status_time DESC, u.id DESC
    )
    FROM incident_updates u
    WHERE u.incident_id = i.id AND u.deleted_at IS NULL
  ) AS updates,
  ARRAY(
    SELECT c.name
    FROM incident_components ic
    JOIN components c ON c.id = ic.component_id AND c.deleted_at IS NULL
    WHERE ic.incident_id = i.id AND ic.deleted_at IS NULL
    ORDER BY c.name
  ) AS components
FROM latest l
JOIN incidents i ON i.id = l.id
ORDER BY l.updated_at DESC, i.id DESC;
