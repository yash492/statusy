<script lang="ts">
	import { page } from '$app/state';
	import LoadState from '#lib/components/app/shared/LoadState.svelte';
	import NoAccess from '#lib/components/app/shared/NoAccess.svelte';
	import * as Empty from '#lib/components/ui/empty/index.js';
	import { can } from '#lib/session.svelte.js';
	import { rememberView, views } from '#lib/views.svelte.js';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();

	const viewId = $derived(page.params.viewId!);
	const view = $derived(views.data?.find((v) => v.public_id === viewId));

	$effect(() => {
		if (view) rememberView(view.public_id);
	});
</script>

<div class="mx-auto flex w-full max-w-5xl flex-col gap-4 p-4 sm:gap-6 sm:p-6">
	{#if !can('views:get')}
		<NoAccess what="views" />
	{:else if !views.data}
		<LoadState error={views.error} onretry={views.reload} />
	{:else if !view}
		<Empty.Root class="border">
			<Empty.Header>
				<Empty.Title>View not found</Empty.Title>
				<Empty.Description>It may have been deleted. Pick another one.</Empty.Description>
			</Empty.Header>
		</Empty.Root>
	{:else}
		<!-- A fresh page, with fresh data, for every URL. -->
		{#key page.url.pathname}
			{@render children()}
		{/key}
	{/if}
</div>
