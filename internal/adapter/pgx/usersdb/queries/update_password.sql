UPDATE users SET password = CRYPT(@password, GEN_SALT('bf', 12)), updated_at = now() WHERE id = @id;
