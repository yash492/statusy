SELECT encode(sha256(convert_to(id, 'UTF8')), 'hex') AS id,
       COALESCE(data->>'ip', '') AS ip,
       COALESCE(data->>'os', '') AS os,
       COALESCE(data->>'browser', '') AS browser,
       COALESCE(data->>'method', '') AS method,
       created_at,
       (data->>'last_active')::timestamptz AS last_active
FROM sessions
WHERE data->>'user_id' = @user_id AND created_at >= now() - make_interval(secs => @ttl)
ORDER BY created_at DESC;
