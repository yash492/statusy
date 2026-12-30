import type { Permission } from '#lib/api.js';

/** The permission grid: one row per resource, with a read and usually a manage permission. */
export const permissionRows: { label: string; get: Permission; manage?: Permission }[] = [
	{ label: 'Views', get: 'views:get', manage: 'views:manage' },
	{ label: 'Notifications', get: 'notifications:get', manage: 'notifications:manage' },
	{ label: 'Users', get: 'users:get', manage: 'users:manage' },
	{ label: 'Roles', get: 'roles:get', manage: 'roles:manage' },
	// Only a Super Admin can change settings, so there is nothing to grant for it.
	{ label: 'SSO settings', get: 'settings:get' }
];
