const dateTime = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' });

export function formatDateTime(value: string | undefined): string {
	return value ? dateTime.format(new Date(value)) : 'Never';
}

/** Returns why a new password is not allowed, or an empty string. bcrypt counts bytes. */
export function passwordProblem(password: string): string {
	const bytes = new TextEncoder().encode(password).length;
	if (bytes < 8) return 'Use at least 8 characters.';
	if (bytes > 72) return 'Use 72 characters or fewer.';
	return '';
}

/** Turns a status such as `in_progress` into `In progress`. */
export function statusLabel(status: string): string {
	const words = status.replaceAll('_', ' ');
	return words.charAt(0).toUpperCase() + words.slice(1);
}

export function monogram(name: string): string {
	const words = name.split(/\s+/).filter(Boolean);
	const letters = words.length > 1 ? words[0][0] + words[1][0] : name.slice(0, 2);
	return letters.toUpperCase();
}
