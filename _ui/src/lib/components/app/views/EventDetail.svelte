<script lang="ts">
	import type { Snippet } from 'svelte';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import ExternalLink from '@lucide/svelte/icons/external-link';
	import { toast } from 'svelte-sonner';
	import type { EventDetail } from '#lib/api.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { formatDateTime, statusLabel } from '#lib/format.js';
	import { linkify, revealHosts, type Part } from '#lib/linkify.js';
	import { views } from '#lib/views.svelte.js';
	import Crumbs from './Crumbs.svelte';
	import Monogram from './Monogram.svelte';
	import StatusDot from './StatusDot.svelte';

	/** An incident or a scheduled maintenance. `details` fills the grid under the title. */
	let { event, source, details }: { event: EventDetail; source: string; details: Snippet } =
		$props();

	const viewId = $derived(page.params.viewId!);
	const view = $derived(views.data!.find((v) => v.public_id === viewId)!);

	const groups = $derived([...Map.groupBy(event.components, (c) => c.group_name || 'Components')]);
	let showAll = $state(false);

	/** A `<` that starts an HTML tag providers use. Any other is ordinary text, like `<your-id>`. */
	const TAG =
		/<(?=!--|\/?(?:a|b|blockquote|br|code|div|em|font|h[1-6]|hr|i|img|li|ol|p|pre|small|span|strong|sub|sup|table|tbody|td|th|thead|tr|u|ul)(?=[\s/>]))/i;

	/** The text of an update with its web links, whether it was written as HTML, Markdown or plain. */
	function parts(description: string): Part[] {
		return revealHosts(
			htmlParts(description).flatMap((part) => (part.href ? [part] : linkify(part.text)))
		);
	}

	/** Some providers send HTML. Only its text and web links are shown. */
	function htmlParts(html: string): Part[] {
		if (!TAG.test(html) && !/&#?\w+;/.test(html)) return [{ text: html }];
		const escaped = html.replace(/</g, (bracket, at) =>
			TAG.test(html.slice(at, at + 16)) ? bracket : '&lt;'
		);
		const spaced = escaped.replace(/<(br|\/p|\/li|\/div)[^<>]*>/gi, '$&\n');
		const { body } = new DOMParser().parseFromString(spaced, 'text/html');

		const result: Part[] = [];
		const texts = document.createTreeWalker(body, NodeFilter.SHOW_TEXT);
		while (texts.nextNode()) {
			const { parentElement, textContent } = texts.currentNode;
			const href = parentElement?.closest('a')?.getAttribute('href')?.trim() ?? '';
			result.push({
				text: textContent ?? '',
				href: /^https?:\/\//i.test(href) ? href : undefined
			});
		}
		if (result.length) {
			result[0].text = result[0].text.trimStart();
			result[result.length - 1].text = result[result.length - 1].text.trimEnd();
		}
		return result;
	}

	async function copyLink() {
		try {
			await navigator.clipboard.writeText(location.href);
			toast.success('Link copied.');
		} catch {
			toast.error("Couldn't copy the link.");
		}
	}
</script>

<svelte:head><title>{event.title} · Statusy</title></svelte:head>

<Crumbs
	items={[
		{ label: view.name, href: resolve('/views/[viewId]', { viewId }) },
		{
			label: event.service.name,
			href: resolve('/views/[viewId]/services/[serviceId]', {
				viewId,
				serviceId: String(event.service.id)
			})
		},
		{ label: event.title }
	]}
/>

<header class="flex flex-col gap-2">
	<div class="flex items-center gap-2 text-sm text-muted-foreground">
		<Monogram name={event.service.name} slug={event.service.slug} />
		{event.service.name}
	</div>
	<h1 class="text-xl font-semibold wrap-anywhere">{event.title}</h1>
	<div class="flex flex-wrap items-center gap-3">
		<StatusDot status={event.status} />
		<Button variant="outline" size="sm" onclick={copyLink}>Copy link</Button>
		{#if /^https?:\/\//.test(source)}
			<Button variant="outline" size="sm" href={source} target="_blank" rel="noreferrer">
				Source <ExternalLink />
			</Button>
		{/if}
	</div>
</header>

<dl class="grid gap-4 rounded-xl border p-4 sm:grid-cols-3">
	{@render details()}
</dl>

{#if event.components.length}
	<section class="flex flex-col gap-3">
		<h2 class="font-semibold">Affected components ({event.components.length})</h2>
		{#each showAll ? groups : groups.slice(0, 2) as [name, components] (name)}
			<div>
				<h3 class="mb-1 text-sm text-muted-foreground">{name} ({components.length})</h3>
				<ul class="flex flex-wrap gap-2">
					{#each components as component (component.id)}
						<li class="rounded-md border px-2 py-1 text-sm">
							{component.name}
							{#if component.recovered}<span class="text-success">· Recovered</span>{/if}
						</li>
					{/each}
				</ul>
			</div>
		{/each}
		{#if groups.length > 2}
			<div>
				<Button variant="ghost" size="sm" onclick={() => (showAll = !showAll)}>
					{showAll ? 'Show fewer' : `Show all ${groups.length} groups`}
				</Button>
			</div>
		{/if}
	</section>
{/if}

<section class="flex flex-col gap-3">
	<h2 class="font-semibold">Updates ({event.updates.length})</h2>
	<ol class="flex flex-col gap-4 border-l pl-4">
		{#each event.updates as update, i (i)}
			<li>
				<div class="flex flex-wrap items-center gap-x-3 text-sm">
					<span class="font-medium">{statusLabel(update.status)}</span>
					<time class="font-mono text-muted-foreground">{formatDateTime(update.status_time)}</time>
				</div>
				<p class="mt-1 text-sm wrap-anywhere whitespace-pre-line text-muted-foreground">
					{#each parts(update.description) as part, j (j)}{#if part.href}<!-- eslint-disable-next-line svelte/no-navigation-without-resolve --><a
								href={part.href}
								target="_blank"
								rel="noreferrer"
								class="underline underline-offset-4 hover:text-foreground">{part.text}</a
							>{:else}{part.text}{/if}{/each}
				</p>
			</li>
		{:else}
			<li class="text-sm text-muted-foreground">No updates.</li>
		{/each}
	</ol>
</section>
