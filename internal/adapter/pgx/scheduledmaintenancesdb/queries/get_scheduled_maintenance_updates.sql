SELECT status, provider_status, description, status_time
FROM scheduled_maintenance_updates
WHERE scheduled_maintenance_id = @id AND deleted_at IS NULL
ORDER BY status_time DESC, id DESC;
