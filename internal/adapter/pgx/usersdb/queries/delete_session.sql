DELETE FROM sessions
WHERE data->>'user_id' = @user_id AND encode(sha256(convert_to(id, 'UTF8')), 'hex') = @hash;
