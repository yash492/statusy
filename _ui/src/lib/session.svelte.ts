import { goto } from '$app/navigation';
import { resolve } from '$app/paths';
import { page } from '$app/state';
import { api, ApiError, setApiHandlers, type Me, type Permission, type Role } from '#lib/api.js';
import { loginUrl } from '#lib/redirect.js';

const SUPER_ADMIN_ROLE_ID = 1;

export const session = $state<{ me: Me | null }>({ me: null });

export function can(permission: Permission): boolean {
	return session.me?.permissions.includes(permission) ?? false;
}

export function isSuperAdmin(): boolean {
	return session.me?.role.id === SUPER_ADMIN_ROLE_ID;
}

export function isSuperAdminRole(roleId: number): boolean {
	return roleId === SUPER_ADMIN_ROLE_ID;
}

/** Whether the signed-in user may give someone this role, or edit the role itself. */
export function holdsRole(role: Role): boolean {
	if (isSuperAdmin()) return true;
	return !role.is_super_admin && role.permissions.every((p) => can(p));
}

/** Re-reads the current user, after something that may have changed their name or permissions. */
export async function refreshMe(): Promise<void> {
	try {
		session.me = await api.profile();
	} catch (error) {
		if (error instanceof ApiError && error.status === 401) await toLogin();
	}
}

/** Catches a sign-out, or another user signing in, from a different tab. */
export async function checkUser(): Promise<void> {
	const before = session.me?.id;
	if (before === undefined) return;
	await refreshMe().catch(() => {});
	// Open pages still hold the previous user's data, so start over.
	if (session.me && session.me.id !== before) location.reload();
}

export async function toLogin(): Promise<void> {
	session.me = null;
	const { pathname, search } = page.url;
	if (pathname === resolve('/login')) return;
	// eslint-disable-next-line svelte/no-navigation-without-resolve -- loginUrl() uses resolve()
	await goto(loginUrl(pathname + search), { replace: true });
}

export async function signOut(): Promise<void> {
	try {
		await api.logout();
	} catch (error) {
		// An already-ended session is as good as signed out.
		if (!(error instanceof ApiError && error.status === 401)) throw error;
	}
	session.me = null;
	await goto(resolve('/login'));
}

setApiHandlers({
	unauthorized: () => void toLogin(),
	forbidden: () => void refreshMe()
});
