INSERT INTO roles (name, permissions) VALUES (@name, @permissions) RETURNING id;
