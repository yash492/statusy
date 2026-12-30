-- Matches no row if it would leave no enabled Super Admin (role ID 1).
UPDATE users SET
    email = @email,
    name = @name,
    role_id = @role_id::int,
    status = @status::text,
    password = COALESCE(CRYPT(@password::text, GEN_SALT('bf', 12)), password),
    updated_at = now()
WHERE id = @id AND (
    role_id <> 1 OR status <> 'enabled'
    OR (@role_id::int = 1 AND @status::text = 'enabled')
    OR EXISTS (SELECT 1 FROM users WHERE role_id = 1 AND status = 'enabled' AND id <> @id)
);
