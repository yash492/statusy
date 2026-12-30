UPDATE users SET name = @name, updated_at = now() WHERE id = @id;
