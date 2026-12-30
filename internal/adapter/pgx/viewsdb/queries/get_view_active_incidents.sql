SELECT
  i.id,
  i.title,
  COALESCE(latest.status, '') AS status,
  i.provider_created_at AS started_at,
  s.id AS service_id,
  s.name AS service_name,
  s.slug AS service_slug
FROM view_services vs
JOIN services s ON s.id = vs.service_id AND s.deleted_at IS NULL
JOIN incidents i ON i.service_id = s.id AND i.deleted_at IS NULL AND NOT i.is_resolved
LEFT JOIN LATERAL (
  SELECT u.status
  FROM incident_updates u
  WHERE u.incident_id = i.id AND u.deleted_at IS NULL
  ORDER BY u.status_time DESC, u.id DESC
  LIMIT 1
) latest ON true
WHERE vs.view_id = @view_id
  AND vs.deleted_at IS NULL
  AND vs.monitor_incidents
  AND (
    vs.include_all_components = true
    OR (NOT i.components_unmatched AND NOT EXISTS (SELECT 1 FROM incident_components ic WHERE ic.incident_id = i.id))
    OR EXISTS (
      SELECT 1 FROM incident_components ic
      WHERE ic.incident_id = i.id
        AND ic.recovered_at IS NULL
        AND (
          ic.component_id IN (SELECT component_id FROM view_service_components WHERE view_service_id = vs.id AND deleted_at IS NULL)
          OR ic.component_id IN (
            SELECT c.id FROM components c
            JOIN view_service_component_groups vscg ON c.component_group_id = vscg.component_group_id
            WHERE vscg.view_service_id = vs.id AND vscg.deleted_at IS NULL AND c.deleted_at IS NULL
          )
        )
    )
  )
ORDER BY i.provider_created_at DESC, i.id DESC
LIMIT @limit;
