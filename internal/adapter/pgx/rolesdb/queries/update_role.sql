-- The Super Admin role (ID 1) cannot be edited.
UPDATE roles SET name = @name, permissions = @permissions, updated_at = now()
WHERE id = @id AND id <> 1;
