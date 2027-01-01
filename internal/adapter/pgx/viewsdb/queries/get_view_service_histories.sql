SELECT
  s.id AS service_id,
  s.name AS service_name,
  s.slug AS service_slug,
  s.created_at,
  (SELECT MIN(provider_created_at) FROM incidents WHERE service_id = s.id AND deleted_at IS NULL) AS first_incident_at,
  NOT EXISTS (SELECT 1 FROM components WHERE service_id = s.id AND deleted_at IS NULL)
    AND NOT EXISTS (SELECT 1 FROM incidents WHERE service_id = s.id AND deleted_at IS NULL)
    AND NOT EXISTS (SELECT 1 FROM scheduled_maintenances WHERE service_id = s.id AND deleted_at IS NULL)
    AS no_data,
  COALESCE(h.id, 0) AS incident_id,
  COALESCE(h.title, '') AS title,
  h.started_at,
  h.resolved_at,
  COALESCE(h.severity, '') AS severity,
  COALESCE(h.groups, '{}') AS groups,
  -- Only a major incident is weighed by the groups it leaves out.
  CASE WHEN h.severity = 'major' THEN (
    SELECT COUNT(DISTINCT COALESCE(c.component_group_id, 0))
    FROM components c
    WHERE c.service_id = s.id
      AND c.deleted_at IS NULL
      AND (
        vs.include_all_components
        OR c.id IN (SELECT component_id FROM view_service_components WHERE view_service_id = vs.id AND deleted_at IS NULL)
        OR c.component_group_id IN (SELECT component_group_id FROM view_service_component_groups WHERE view_service_id = vs.id AND deleted_at IS NULL)
      )
  ) ELSE 0 END AS group_count
FROM view_services vs
JOIN services s ON s.id = vs.service_id AND s.deleted_at IS NULL
LEFT JOIN LATERAL (
  SELECT i.id, i.title, i.provider_created_at AS started_at, e.ended_at AS resolved_at, i.severity, a.groups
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
  CROSS JOIN LATERAL (
    -- The incident's components, and those of them the view watches.
    SELECT
      COUNT(*) = 0 AND NOT i.components_unmatched AS no_components,
      COUNT(*) FILTER (WHERE w.watched) AS watched,
      COUNT(*) FILTER (WHERE w.watched AND ic.recovered_at IS NULL) AS affected,
      MAX(ic.recovered_at) FILTER (WHERE w.watched) AS last_recovered_at,
      bool_and(ic.recovered_at IS NOT NULL) AS all_recovered,
      MAX(ic.recovered_at) AS last_of_all_recovered_at
    FROM incident_components ic
    CROSS JOIN LATERAL (
      SELECT
        ic.component_id IN (SELECT component_id FROM view_service_components WHERE view_service_id = vs.id AND deleted_at IS NULL)
        OR ic.component_id IN (
          SELECT c.id FROM components c
          JOIN view_service_component_groups vscg ON c.component_group_id = vscg.component_group_id
          WHERE vscg.view_service_id = vs.id AND vscg.deleted_at IS NULL AND c.deleted_at IS NULL
        ) AS watched
    ) w
    WHERE ic.incident_id = i.id
  ) m
  CROSS JOIN LATERAL (
    -- For the view, an incident is over once everything it watches has recovered.
    SELECT CASE
      WHEN vs.include_all_components OR m.no_components OR m.affected > 0 THEN r.resolved_at
      ELSE LEAST(r.resolved_at, m.last_recovered_at)
    END AS ended_at
  ) e
  CROSS JOIN LATERAL (
    -- The groups affected, without those that recovered before the end.
    -- If every component has, those that recovered last still count.
    SELECT array_agg(DISTINCT COALESCE(c.component_group_id, 0)) AS groups
    FROM incident_components ic
    JOIN components c ON c.id = ic.component_id AND c.deleted_at IS NULL
    WHERE i.severity = 'major'
      AND ic.incident_id = i.id
      AND (ic.recovered_at IS NULL OR ic.recovered_at >= e.ended_at
        OR (m.all_recovered AND ic.recovered_at = m.last_of_all_recovered_at))
      AND (
        vs.include_all_components
        OR c.id IN (SELECT component_id FROM view_service_components WHERE view_service_id = vs.id AND deleted_at IS NULL)
        OR c.component_group_id IN (SELECT component_group_id FROM view_service_component_groups WHERE view_service_id = vs.id AND deleted_at IS NULL)
      )
  ) a
  WHERE vs.monitor_incidents
    AND i.service_id = s.id
    AND i.deleted_at IS NULL
    AND (vs.include_all_components OR m.no_components OR m.watched > 0)
    AND ((NOT i.is_resolved AND e.ended_at IS NULL) OR GREATEST(e.ended_at, i.provider_created_at) >= @since)
) h ON true
WHERE vs.view_id = @view_id
  AND (@service_ids::bigint[] IS NULL OR vs.service_id = ANY(@service_ids::bigint[]))
  AND (
    @search::text = ''
    OR s.name ILIKE '%' || @search || '%'
    OR s.slug ILIKE '%' || @search || '%'
  )
  AND vs.deleted_at IS NULL;
