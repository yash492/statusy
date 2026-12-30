UPDATE users SET loggedin_at = now() WHERE id = @id;
