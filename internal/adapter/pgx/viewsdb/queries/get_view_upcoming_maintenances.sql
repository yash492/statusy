SELECT
  sm.id,
  sm.title,
  COALESCE(latest.status, '') AS status,
  sm.starts_at,
  sm.ends_at,
  s.id AS service_id,
  s.name AS service_name,
  s.slug AS service_slug
FROM view_services vs
JOIN services s ON s.id = vs.service_id AND s.deleted_at IS NULL
JOIN scheduled_maintenances sm ON sm.service_id = s.id AND sm.deleted_at IS NULL
  AND sm.starts_at < @until
LEFT JOIN LATERAL (
  SELECT u.status
  FROM scheduled_maintenance_updates u
  WHERE u.scheduled_maintenance_id = sm.id AND u.deleted_at IS NULL
  ORDER BY u.status_time DESC, u.id DESC
  LIMIT 1
) latest ON true
WHERE vs.view_id = @view_id
  AND vs.deleted_at IS NULL
  AND vs.monitor_scheduled_maintenances
  AND latest.status IS DISTINCT FROM 'completed'
  AND (sm.ends_at > @from OR latest.status IN ('in_progress', 'verifying'))
  AND (
    vs.include_all_components = true
    OR (NOT sm.components_unmatched AND NOT EXISTS (SELECT 1 FROM scheduled_maintenance_components smc WHERE smc.scheduled_maintenance_id = sm.id))
    OR EXISTS (
      SELECT 1 FROM scheduled_maintenance_components smc
      WHERE smc.scheduled_maintenance_id = sm.id
        AND (
          smc.component_id IN (SELECT component_id FROM view_service_components WHERE view_service_id = vs.id AND deleted_at IS NULL)
          OR smc.component_id IN (
            SELECT c.id FROM components c
            JOIN view_service_component_groups vscg ON c.component_group_id = vscg.component_group_id
            WHERE vscg.view_service_id = vs.id AND vscg.deleted_at IS NULL AND c.deleted_at IS NULL
          )
        )
    )
  )
ORDER BY sm.starts_at ASC, sm.id DESC
LIMIT @limit;
