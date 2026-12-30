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
