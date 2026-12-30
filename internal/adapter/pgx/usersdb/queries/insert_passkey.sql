INSERT INTO passkeys (user_id, name, credential_id, credential)
VALUES (@user_id, @name, @credential_id, @credential)
RETURNING id, created_at;
