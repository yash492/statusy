<script lang="ts">
	import type { Snippet } from 'svelte';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import type { View } from '#lib/api.js';
	import { can } from '#lib/session.svelte.js';
	import { cn } from '#lib/utils.js';

	let { view, pill, actions }: { view: View; pill?: Snippet; actions?: Snippet } = $props();

	const params = $derived({ viewId: view.public_id });
	const tabs = $derived(
		[
			{ label: 'Services', href: resolve('/views/[viewId]', params), show: true },
			{
				label: 'Notifications',
				href: resolve('/views/[viewId]/notifications', params),
				show: can('notifications:get')
			},
			{
				label: 'Settings',
				href: resolve('/views/[viewId]/settings', params),
				show: can('views:manage')
			}
		].filter((tab) => tab.show)
	);
</script>

<svelte:head><title>{view.name} · Statusy</title></svelte:head>

<header class="flex flex-wrap items-start justify-between gap-3">
	<div class="min-w-0">
		<div class="flex flex-wrap items-center gap-3">
			<h1 class="text-xl font-semibold wrap-anywhere">{view.name}</h1>
			{@render pill?.()}
		</div>
		{#if view.description}
			<p class="mt-1 hidden text-sm text-muted-foreground sm:block">{view.description}</p>
		{/if}
	</div>
	{@render actions?.()}
</header>

<!-- Phones are for reading status, so the management tabs are left out. -->
<nav aria-label="View sections" class="hidden gap-4 border-b sm:flex">
	{#each tabs as tab (tab.href)}
		<a
			href={tab.href}
			aria-current={page.url.pathname === tab.href ? 'page' : undefined}
			class={cn(
				'-mb-px border-b-2 border-transparent py-2 text-sm text-muted-foreground',
				'aria-[current=page]:border-foreground aria-[current=page]:text-foreground'
			)}
		>
			{tab.label}
		</a>
	{/each}
</nav>
