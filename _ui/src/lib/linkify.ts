export type Part = { text: string; href?: string };

/** A Markdown backslash escape. */
const ESCAPE = /\\([!-/:-@[-`{-~])/g;
/** An escaped character, which opens and closes nothing, or a bracket. */
const BRACKET = /\\[\s\S]|[[\]]/g;
/**
 * The `(address)` after a Markdown label. It may hold one level of brackets and stops before the
 * next `](`, so no two matches read the same text and long input stays quick.
 */
const TARGET =
	/\(\s*(https?:\/\/(?:\\\S|[^\s()\\\]]|\](?!\()|\((?:\\\S|[^\s()\\\]]|\](?!\())*\))*)\s*\)/iy;
/** A plain address, up to a space or a character that cannot be part of it. */
const ADDRESS = /https?:\/\/(?:[^\s<>"`|\]\u200b-\u200d。、，（）]|\](?!\())*/gi;

const PAIRS: Record<string, string> = { ')': '(', ']': '[', '}': '{' };

const unescapeText = (text: string) => text.replace(ESCAPE, '$1');

/** Drops the punctuation that follows an address. A closing bracket stays if the address opened it. */
function trimAddress(address: string): string {
	const count: Record<string, number> = {};
	for (const c of address) count[c] = (count[c] ?? 0) + 1;
	let end = address.length;
	for (; end > 0; end--) {
		const c = address[end - 1];
		const open = PAIRS[c];
		if (open && (count[c] ?? 0) > (count[open] ?? 0)) count[c]--;
		else if (!".,;:!?'*’‘“”…".includes(c)) break;
	}
	return address.slice(0, end);
}

/** Text outside Markdown links: its plain addresses become links and its escapes are removed. */
function plain(text: string, result: Part[]) {
	let done = 0;
	for (const match of text.matchAll(ADDRESS)) {
		const address = trimAddress(unescapeText(match[0]));
		if (!URL.canParse(address)) continue;
		// What was trimmed off the address is ordinary text again.
		const rest = unescapeText(match[0]).slice(address.length);
		result.push({ text: unescapeText(text.slice(done, match.index)) });
		result.push({ text: address, href: address }, { text: rest });
		done = match.index + match[0].length;
	}
	result.push({ text: unescapeText(text.slice(done)) });
}

/** Text that reads as a web address, and the host it names. */
const LOOKS_LIKE_ADDRESS = /^\s*(?:https?:\/\/)?((?:[\p{L}\p{N}-]+\.)+\p{L}{2,})(?=[/:?#\s]|$)/iu;

const bareHost = (address: string) => new URL(address).hostname.replace(/^www\./, '');

/** Names the real host after a link whose text reads as an address somewhere else. */
export function revealHosts(parts: Part[]): Part[] {
	return parts.flatMap((part) => {
		if (!part.href || !URL.canParse(part.href)) return [part];
		const claimed = LOOKS_LIKE_ADDRESS.exec(part.text)?.[1];
		// A name before an `@` reads like the host, but is not.
		const misleading =
			new URL(part.href).username !== '' ||
			(claimed !== undefined &&
				URL.canParse(`https://${claimed}`) &&
				bareHost(`https://${claimed}`) !== bareHost(part.href));
		return misleading ? [part, { text: ` (${new URL(part.href).hostname})` }] : [part];
	});
}

/**
 * Splits text into plain parts and links: Markdown `[label](address)` and bare web addresses.
 * Other Markdown is left as it is. Only `http://` and `https://` become links.
 */
export function linkify(text: string): Part[] {
	const result: Part[] = [];
	const open: number[] = [];
	let done = 0;
	for (const match of text.matchAll(BRACKET)) {
		if (match[0] === '[') open.push(match.index);
		if (match[0] !== ']') continue;
		const start = open.pop();
		if (start === undefined) continue;
		TARGET.lastIndex = match.index + 1;
		const target = TARGET.exec(text);
		if (!target) continue;
		const href = unescapeText(target[1]);
		if (!URL.canParse(href)) continue;
		plain(text.slice(done, start), result);
		result.push({ text: unescapeText(text.slice(start + 1, match.index)) || href, href });
		done = TARGET.lastIndex;
		// A link cannot hold another one.
		open.length = 0;
	}
	plain(text.slice(done), result);
	return result.filter((part) => part.text);
}
