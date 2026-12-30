package roles

import "slices"

const (
	ViewsGet            = "views:get"
	ViewsManage         = "views:manage"
	NotificationsGet    = "notifications:get"
	NotificationsManage = "notifications:manage"
	UsersGet            = "users:get"
	UsersManage         = "users:manage"
	RolesGet            = "roles:get"
	RolesManage         = "roles:manage"
	SettingsGet         = "settings:get"
)

// Permissions lists every permission, in display order.
var Permissions = []string{
	ViewsGet, ViewsManage,
	NotificationsGet, NotificationsManage,
	UsersGet, UsersManage,
	RolesGet, RolesManage,
	SettingsGet,
}

// SuperAdminID is the role that passes every check and cannot be edited or deleted.
const SuperAdminID = 1

type Role struct {
	ID          int
	Name        string
	Permissions []string
	UserCount   int
}

func (r Role) IsSuperAdmin() bool {
	return r.ID == SuperAdminID
}

func (r Role) Can(permission string) bool {
	return r.IsSuperAdmin() || slices.Contains(r.Permissions, permission)
}

// Covers reports whether a holder of r holds every permission of other, and so
// may hand it out. Only a Super Admin covers the Super Admin role.
func (r Role) Covers(other Role) bool {
	if r.IsSuperAdmin() {
		return true
	}
	if other.IsSuperAdmin() {
		return false
	}
	return !slices.ContainsFunc(other.Permissions, func(p string) bool { return !r.Can(p) })
}

// SetupRoles are created at first-run setup. All but the first are ordinary
// roles that can be edited or deleted.
var SetupRoles = []Role{
	{ID: SuperAdminID, Name: "Super Admin", Permissions: Permissions},
	{Name: "Member", Permissions: []string{ViewsGet, ViewsManage, NotificationsGet, NotificationsManage}},
	{Name: "Viewer", Permissions: []string{ViewsGet}},
}
