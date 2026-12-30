SELECT r.id, r.name, r.permissions, count(u.id) AS user_count
FROM roles r
LEFT JOIN users u ON u.role_id = r.id
WHERE @id::int = 0 OR r.id = @id::int
GROUP BY r.id
ORDER BY r.id;
