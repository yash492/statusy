SELECT u.id, COALESCE(u.email, '') AS email, u.name, u.status, u.type, u.password IS NOT NULL AS has_password,
       u.loggedin_at, u.created_at, u.updated_at,
       COALESCE(t.confirmed, false) AS totp_enabled,
       (SELECT count(*) FROM passkeys p WHERE p.user_id = u.id) AS passkey_count,
       r.id AS role_id, r.name AS role_name, r.permissions AS role_permissions
FROM users u
JOIN roles r ON r.id = u.role_id
LEFT JOIN user_totp t ON t.user_id = u.id
WHERE (@id::int = 0 OR u.id = @id::int)
  AND (@email::text = '' OR u.email = @email::text)
  AND (@token_hash::text = '' OR u.token_hash = @token_hash::text)
ORDER BY u.id;
