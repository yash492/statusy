import { errorMessage } from '#lib/api.js';

/** Data fetched by a page, with its loading and error state. Reloading keeps the old data. */
export function resource<T>(fetcher: () => Promise<T>) {
	let data = $state.raw<T>();
	let error = $state('');
	let latest = 0;

	async function reload() {
		const request = ++latest;
		error = '';
		try {
			const result = await fetcher();
			if (request === latest) data = result;
		} catch (e) {
			if (request === latest) error = errorMessage(e);
		}
	}

	function set(value: T) {
		++latest;
		error = '';
		data = value;
	}

	return {
		get data() {
			return data;
		},
		get error() {
			return error;
		},
		set,
		reload
	};
}
