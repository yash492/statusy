-- Pass an empty keep_id to delete all of them.
DELETE FROM sessions WHERE data->>'user_id' = @user_id AND id <> @keep_id;
