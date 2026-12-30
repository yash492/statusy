SELECT
  s.id AS service_id,
  s.name AS service_name,
  s.slug AS service_slug,
  s.created_at,
  (SELECT MIN(provider_created_at) FROM incidents WHERE service_id = s.id AND deleted_at IS NULL) AS first_incident_at,
  h.started_at,
  h.resolved_at
FROM view_services vs
JOIN services s ON s.id = vs.service_id AND s.deleted_at IS NULL
LEFT JOIN LATERAL (
  SELECT i.provider_created_at AS started_at, r.resolved_at
  FROM incidents i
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
  WHERE vs.monitor_incidents
    AND i.service_id = s.id
    AND i.deleted_at IS NULL
    AND (NOT i.is_resolved OR GREATEST(r.resolved_at, i.provider_created_at) >= @since)
    AND (
      vs.include_all_components = true
      OR NOT EXISTS (SELECT 1 FROM incident_components ic WHERE ic.incident_id = i.id)
      OR EXISTS (
        SELECT 1 FROM incident_components ic
        WHERE ic.incident_id = i.id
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
) h ON true
WHERE vs.view_id = @view_id
  AND vs.service_id = ANY(@service_ids::bigint[])
  AND vs.deleted_at IS NULL;
