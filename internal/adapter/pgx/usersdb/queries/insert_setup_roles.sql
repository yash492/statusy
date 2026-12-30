INSERT INTO roles (id, name, permissions) VALUES
    (1, @admin_name, @admin_permissions),
    (DEFAULT, @member_name, @member_permissions),
    (DEFAULT, @viewer_name, @viewer_permissions)
ON CONFLICT DO NOTHING;
