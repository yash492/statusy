<script lang="ts">
	import ChevronLeft from '@lucide/svelte/icons/chevron-left';
	import * as Breadcrumb from '#lib/components/ui/breadcrumb/index.js';

	/** The last item is the current page; the others link somewhere. Phones get a back link. */
	let { items }: { items: { label: string; href?: string }[] } = $props();

	const back = $derived(items.findLast((item) => item.href));
</script>

{#if back}
	<!-- eslint-disable-next-line svelte/no-navigation-without-resolve -->
	<a href={back.href} class="flex items-center gap-1 text-sm text-muted-foreground sm:hidden">
		<ChevronLeft class="size-4 shrink-0" />
		<span class="truncate">{back.label}</span>
	</a>
{/if}
<Breadcrumb.Root class="hidden sm:block">
	<Breadcrumb.List>
		{#each items as item, i (i)}
			{#if i}<Breadcrumb.Separator />{/if}
			<Breadcrumb.Item>
				{#if item.href}
					<Breadcrumb.Link href={item.href}>{item.label}</Breadcrumb.Link>
				{:else}
					<Breadcrumb.Page>{item.label}</Breadcrumb.Page>
				{/if}
			</Breadcrumb.Item>
		{/each}
	</Breadcrumb.List>
</Breadcrumb.Root>
