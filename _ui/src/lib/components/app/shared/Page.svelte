<script lang="ts">
	import type { Snippet } from 'svelte';

	let {
		title,
		description,
		actions,
		children
	}: { title: string; description: string; actions?: Snippet; children: Snippet } = $props();
</script>

<svelte:head><title>{title} · Statusy</title></svelte:head>

<div class="mx-auto flex w-full max-w-5xl flex-col gap-6 p-4 sm:p-6">
	<header class="flex flex-wrap items-start justify-between gap-3">
		<div>
			<h1 class="text-xl font-semibold">{title}</h1>
			<p class="hidden text-sm text-muted-foreground sm:block">{description}</p>
		</div>
		{@render actions?.()}
	</header>
	{@render children()}
</div>
