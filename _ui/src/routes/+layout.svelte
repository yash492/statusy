<script lang="ts">
	import favicon from '#lib/assets/favicon.svg';
	import Navbar from '#lib/components/app/layout/navbar/Navbar.svelte';
	import type { LayoutProps } from './$types';
	import './layout.css';

	let { children }: LayoutProps = $props();
</script>

<svelte:head>
	<link rel="icon" href={favicon} />
</svelte:head>

<Navbar />

<main>
	{@render children()}
</main>
