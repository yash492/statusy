UPDATE users SET password = CRYPT(@password, GEN_SALT('bf')), updated_at = now() WHERE id = @id;
