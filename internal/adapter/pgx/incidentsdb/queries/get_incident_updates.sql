SELECT status, provider_status, description, status_time
FROM incident_updates
WHERE incident_id = @id AND deleted_at IS NULL
ORDER BY status_time DESC, id DESC;
