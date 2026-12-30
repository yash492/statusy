import { redirect } from '@sveltejs/kit';
import { resolve } from '$app/paths';
import { api, ApiError, errorMessage } from '#lib/api.js';
import { loginUrl, safeNext } from '#lib/redirect.js';
import { session } from '#lib/session.svelte.js';
import type { LayoutLoad } from './$types';

export const ssr = false;
export const prerender = false;

export const load: LayoutLoad = async ({ url }) => {
	const path = url.pathname;
	const next = url.searchParams.get('next');
	let setupRequired = false;

	// An error thrown by the root layout cannot be retried in the app, so return it instead.
	try {
		if (!session.me) {
			setupRequired = (await api.authStatus()).setup_required;
			if (!setupRequired) {
				session.me = await api.profile().catch((error) => {
					if (error instanceof ApiError && error.status === 401) return null;
					throw error;
				});
			}
		}
	} catch (error) {
		return { loadError: errorMessage(error) };
	}

	if (setupRequired) {
		if (path !== resolve('/setup')) redirect(307, resolve('/setup'));
	} else if (!session.me) {
		if (path === resolve('/setup')) redirect(307, resolve('/login'));
		if (path !== resolve('/login')) redirect(307, loginUrl(path + url.search));
	} else if (path === resolve('/login') || path === resolve('/setup')) {
		redirect(307, safeNext(next));
	}

	return { loadError: '' };
};
