SELECT c.id, c.name, g.name AS group_name
FROM scheduled_maintenance_components ac
JOIN components c ON c.id = ac.component_id AND c.deleted_at IS NULL
LEFT JOIN component_groups g ON g.id = c.component_group_id AND g.deleted_at IS NULL
WHERE ac.scheduled_maintenance_id = @id AND ac.deleted_at IS NULL
ORDER BY g.name NULLS FIRST, c.name, c.id;
