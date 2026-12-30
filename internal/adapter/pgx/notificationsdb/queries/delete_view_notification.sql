UPDATE view_notifications
SET deleted_at = now(), updated_at = now()
WHERE id = $1 AND view_id = $2 AND deleted_at IS NULL;
