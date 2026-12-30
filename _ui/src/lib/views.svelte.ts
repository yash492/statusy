import { api } from '#lib/api.js';
import { resource } from '#lib/resource.svelte.js';

const LAST_VIEW = 'statusy:last-view';

/** Every view, shared by the switcher and the view pages. */
export const views = resource(async () => (await api.views()).views);

export function lastViewId(): string | null {
	return localStorage.getItem(LAST_VIEW);
}

export function rememberView(id: string): void {
	localStorage.setItem(LAST_VIEW, id);
}
