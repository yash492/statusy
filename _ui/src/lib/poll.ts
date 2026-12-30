/** Calls `reload` now and then every 30 seconds while the tab is visible. Returns a cleanup. */
export function poll(reload: () => unknown): () => void {
	void reload();
	const timer = setInterval(() => {
		if (document.visibilityState === 'visible') void reload();
	}, 30_000);
	return () => clearInterval(timer);
}
