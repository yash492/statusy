UPDATE user_totp SET last_step = @step, confirmed = true WHERE user_id = @user_id AND last_step < @step;
