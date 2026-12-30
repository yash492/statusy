WITH totp AS (DELETE FROM user_totp WHERE user_id = @id),
     keys AS (DELETE FROM passkeys WHERE user_id = @id)
UPDATE users SET updated_at = now() WHERE id = @id;
