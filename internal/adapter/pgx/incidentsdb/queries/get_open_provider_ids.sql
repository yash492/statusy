SELECT provider_id
FROM incidents
WHERE service_id = @service_id AND NOT is_resolved AND deleted_at IS NULL
ORDER BY id;
