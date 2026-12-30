-- Matches no row if it would leave no enabled Super Admin (role ID 1) who is a
-- person: API users never count.
DELETE FROM users
WHERE id = @id AND (
    role_id <> 1 OR status <> 'enabled' OR type = 'api'
    OR EXISTS (SELECT 1 FROM users WHERE role_id = 1 AND status = 'enabled' AND type = 'user' AND id <> @id)
);
