SELECT
    i.id AS incident_id,
    iu.id AS update_id,
    i.title,
    iu.status,
    iu.description,
    i.provider_id,
    s.name AS service_name,
    COALESCE(
        json_agg(
            json_build_object(
                'name', c.name,
                'group_name', cg.name
            )
        ) FILTER (
            WHERE
                c.name IS NOT NULL
        ),
        '[]'
    ) AS components,
    iu.status_time AS updated_at,
    i.link
FROM
    incident_updates iu
    JOIN incidents i ON i.id = iu.incident_id
    JOIN services s ON s.id = i.service_id
    LEFT JOIN incident_components ic ON ic.incident_id = i.id
        AND (ic.recovered_at IS NULL OR iu.status = 'resolved' OR NOT EXISTS (
            SELECT 1 FROM incident_updates p
            WHERE p.incident_id = i.id AND p.deleted_at IS NULL
                AND p.status_time > ic.recovered_at AND p.status_time < iu.status_time
        ))
    LEFT JOIN components c ON c.id = ic.component_id
    LEFT JOIN component_groups cg ON cg.id = c.component_group_id
WHERE
    iu.id = $1
GROUP BY
    i.id,
    iu.id,
    i.title,
    iu.status,
    iu.description,
    i.provider_id,
    s.name,
    iu.status_time,
    i.link;
