<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { api, errorMessage } from '#lib/api.js';
	import LoadState from '#lib/components/app/shared/LoadState.svelte';
	import NoAccess from '#lib/components/app/shared/NoAccess.svelte';
	import { can } from '#lib/session.svelte.js';
	import { lastViewId, views } from '#lib/views.svelte.js';

	const allowed = $derived(can('views:get'));
	let error = $state('');

	async function open() {
		error = '';
		try {
			// Also creates the default view on a new install.
			const fallback = await api.defaultView();
			// The switcher may have loaded the list before that view existed.
			await views.reload();
			const last = lastViewId();
			const known = last && views.data?.some((v) => v.public_id === last);
			await goto(resolve('/views/[viewId]', { viewId: known ? last : fallback.public_id }), {
				replace: true
			});
		} catch (e) {
			error = errorMessage(e);
		}
	}

	$effect(() => {
		if (allowed) void open();
	});
</script>

<svelte:head><title>Statusy</title></svelte:head>

<div class="mx-auto w-full max-w-5xl p-4 sm:p-6">
	{#if !allowed}
		<NoAccess what="views" />
	{:else}
		<LoadState {error} onretry={open} />
	{/if}
</div>
