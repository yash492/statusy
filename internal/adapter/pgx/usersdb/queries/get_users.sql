SELECT u.id, u.email, u.name, u.status, u.password IS NOT NULL AS has_password,
       u.loggedin_at, u.created_at,
       r.id AS role_id, r.name AS role_name, r.permissions AS role_permissions
FROM users u
JOIN roles r ON r.id = u.role_id
WHERE (@id::int = 0 OR u.id = @id::int)
  AND (@email::text = '' OR u.email = @email::text)
ORDER BY u.id;
