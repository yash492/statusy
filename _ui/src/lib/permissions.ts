import type { Permission } from '#lib/api.js';

/** The permission grid: one row per resource, with a read and a manage permission. */
export const permissionRows: { label: string; get: Permission; manage: Permission }[] = [
	{ label: 'Views', get: 'views:get', manage: 'views:manage' },
	{ label: 'Notifications', get: 'notifications:get', manage: 'notifications:manage' },
	{ label: 'Users', get: 'users:get', manage: 'users:manage' },
	{ label: 'Roles', get: 'roles:get', manage: 'roles:manage' }
];
