-- The Super Admin role (ID 1) cannot be deleted. Roles in use are kept by the users foreign key.
DELETE FROM roles WHERE id = @id AND id <> 1;
