SELECT secret, confirmed FROM user_totp WHERE user_id = @user_id;
