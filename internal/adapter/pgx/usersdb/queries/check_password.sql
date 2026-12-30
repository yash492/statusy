SELECT COALESCE(CRYPT(@password, password) = password, false) FROM users WHERE id = @id;
