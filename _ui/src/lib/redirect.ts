import { resolve } from '$app/paths';

/** Returns `next` only if it is a path on this origin, otherwise the home page. */
export function safeNext(next: string | null): string {
	const home = resolve('/');
	if (!next?.startsWith('/') || !URL.canParse(next, location.origin)) return home;

	const url = new URL(next, location.origin);
	const path = url.pathname;
	if (url.origin !== location.origin || path.startsWith('//')) return home;
	if (path === resolve('/login') || path === resolve('/setup')) return home;

	return path + url.search + url.hash;
}

export function loginUrl(next: string): string {
	const login = resolve('/login');
	return next === resolve('/') ? login : `${login}?${new URLSearchParams({ next })}`;
}
