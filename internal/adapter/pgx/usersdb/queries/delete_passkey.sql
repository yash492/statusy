DELETE FROM passkeys WHERE id = @id::bigint AND user_id = @user_id;
