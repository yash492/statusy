<script lang="ts">
	import { page } from '$app/state';
	import CopyField from '#lib/components/app/shared/CopyField.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as Dialog from '#lib/components/ui/dialog/index.js';

	let { name, slug }: { name: string; slug: string } = $props();

	let open = $state(false);

	const base = $derived(`${page.url.origin}/api/statuspages/${encodeURIComponent(slug)}/feed`);
</script>

<svelte:head>
	<link rel="alternate" type="application/rss+xml" title="{name} (RSS)" href="{base}.rss" />
	<link rel="alternate" type="application/atom+xml" title="{name} (Atom)" href="{base}.atom" />
</svelte:head>

<Button variant="outline" onclick={() => (open = true)}>Subscribe</Button>

<Dialog.Root bind:open>
	<Dialog.Content>
		<Dialog.Header>
			<Dialog.Title>Subscribe to {name}</Dialog.Title>
			<Dialog.Description>
				Incidents and scheduled maintenance for all of {name}, not only the components in this view.
				No sign-in needed.
			</Dialog.Description>
		</Dialog.Header>
		<CopyField label="RSS feed" value="{base}.rss" />
		<CopyField label="Atom feed" value="{base}.atom" />
		<CopyField label="Slack (paste into a channel)" value="/feed subscribe {base}.rss" />
	</Dialog.Content>
</Dialog.Root>
