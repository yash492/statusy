INSERT INTO users (email, name, password, role_id, status)
VALUES (@email, @name, CRYPT(@password, GEN_SALT('bf', 12)), @role_id, @status)
RETURNING id;
