-- Always returns one row and always runs one bcrypt comparison, against a dummy
-- salt when there is no such password, so timing does not reveal which emails exist.
SELECT COALESCE(u.id, 0),
       COALESCE(CRYPT(@password, COALESCE(u.password, '$2a$12$......................')) = u.password, false)
FROM (SELECT 1) AS one
LEFT JOIN users u ON u.email = @email;
