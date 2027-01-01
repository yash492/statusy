<script lang="ts">
	import { refreshAll } from '$app/navigation';
	import { asset } from '$app/paths';
	import Navbar from '#lib/components/app/layout/navbar/Navbar.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as Empty from '#lib/components/ui/empty/index.js';
	import { Toaster } from '#lib/components/ui/sonner/index.js';
	import { checkUser, session } from '#lib/session.svelte.js';
	import type { LayoutProps } from './$types';
	import './layout.css';

	let { data, children }: LayoutProps = $props();
</script>

<svelte:document onvisibilitychange={() => document.visibilityState === 'visible' && checkUser()} />

<svelte:head>
	<title>Statusy</title>
	<link rel="icon" href={asset('logos/statusy.svg')} type="image/svg+xml" />
</svelte:head>

{#if data.loadError}
	<Empty.Root class="min-h-screen">
		<Empty.Header>
			<Empty.Title>Statusy is unavailable</Empty.Title>
			<Empty.Description>{data.loadError}</Empty.Description>
		</Empty.Header>
		<Empty.Content>
			<Button variant="outline" onclick={() => refreshAll()}>Try again</Button>
		</Empty.Content>
	</Empty.Root>
{:else}
	{#if session.me}
		<Navbar />
	{/if}

	<main>
		{@render children()}
	</main>
{/if}

<Toaster />
