<script lang="ts">
	import { monogram } from '#lib/format.js';
	import { serviceLogoUrl } from '#lib/service-logos.js';

	let { name, slug }: { name: string; slug?: string } = $props();
	let failed = $state(false);
	const url = $derived(serviceLogoUrl(slug));

	$effect(() => {
		void url;
		failed = false;
	});
</script>

<span
	class="flex size-9 shrink-0 items-center justify-center overflow-hidden rounded-lg border bg-muted font-mono text-xs font-medium"
	aria-hidden="true"
>
	{#if url && !failed}
		<img
			src={url}
			alt=""
			class="size-5 object-contain"
			loading="lazy"
			referrerpolicy="no-referrer"
			onerror={() => (failed = true)}
		/>
	{:else}
		{monogram(name)}
	{/if}
</span>
