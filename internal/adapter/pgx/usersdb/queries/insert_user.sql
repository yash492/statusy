INSERT INTO users (email, name, password, role_id, status)
VALUES (@email, @name, CRYPT(@password, GEN_SALT('bf')), @role_id, @status)
RETURNING id;
