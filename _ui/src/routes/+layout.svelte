<script lang="ts">
	import favicon from '#lib/assets/favicon.svg';
	import { Toaster } from '#lib/components/ui/sonner/index.js';
	import './layout.css';

	let { children } = $props();
</script>

<svelte:head>
	<title>Statusy</title>
	<link rel="icon" href={favicon} />
</svelte:head>

{@render children()}

<Toaster />
