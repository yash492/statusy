WITH
    incident_status_cte AS (
        SELECT
            incidents.id AS id,
            incidents.service_id AS service_id,
            incidents.title AS title,
            incident_updates.status AS status,
            provider_created_at,
            link,
            is_resolved,
            ROW_NUMBER() OVER (
                PARTITION BY
                    incident_updates.incident_id
                ORDER BY incident_updates.status_time DESC, incident_updates.id DESC
            ) as rank_
        FROM incidents
            JOIN incident_updates ON incidents.id = incident_updates.incident_id
        WHERE
            incidents.service_id = @service_id
            AND incidents.deleted_at IS NULL
            AND (
                @has_filter::boolean = false
                OR (NOT incidents.components_unmatched AND NOT EXISTS (SELECT 1 FROM incident_components ic WHERE ic.incident_id = incidents.id))
                OR EXISTS (
                    SELECT 1 FROM incident_components ic
                    WHERE ic.incident_id = incidents.id
                      AND (
                        ic.component_id = ANY(@component_ids::int[])
                        OR ic.component_id IN (
                          SELECT c.id FROM components c
                          WHERE c.component_group_id = ANY(@component_group_ids::int[])
                            AND c.deleted_at IS NULL
                        )
                      )
                )
            )
    ),
    page AS (
        SELECT
            id,
            service_id,
            title,
            status,
            link,
            provider_created_at,
            is_resolved,
            COUNT(*) OVER() AS total_count
        FROM incident_status_cte
        WHERE
            rank_ = 1
        ORDER BY 
            is_resolved, provider_created_at DESC, id DESC
        OFFSET
            @offset
        LIMIT @limit
    )
SELECT i.id, i.service_id, i.title, i.status, i.link, i.provider_created_at, i.total_count, r.resolved_at
FROM page i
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
ORDER BY
    i.is_resolved, i.provider_created_at DESC, i.id DESC
