<script lang="ts" module>
	export type PanelItem = {
		key: string;
		title: string;
		subtitle: string;
		meta: string;
		tone: 'down' | 'warning' | 'info' | 'muted';
		href: string;
	};
</script>

<script lang="ts">
	import { Button } from '#lib/components/ui/button/index.js';
	import * as Sheet from '#lib/components/ui/sheet/index.js';
	import { cn } from '#lib/utils.js';
	import Pager from './Pager.svelte';

	let {
		title,
		items,
		count,
		empty
	}: { title: string; items: PanelItem[]; count: number; empty: string } = $props();

	const PAGE_SIZE = 10;
	let open = $state(false);
	let pageNumber = $state(1);

	const tones = {
		down: 'bg-destructive',
		warning: 'bg-warning',
		info: 'bg-info',
		muted: 'bg-muted-foreground'
	};
</script>

{#snippet row(item: PanelItem)}
	<!-- eslint-disable-next-line svelte/no-navigation-without-resolve -->
	<a href={item.href} class="flex items-center gap-3 rounded-md p-2 hover:bg-muted">
		<span class={cn('size-2 shrink-0 rounded-full', tones[item.tone])}></span>
		<span class="min-w-0 flex-1">
			<span class="block truncate text-sm font-medium">{item.title}</span>
			<span class="block truncate text-xs text-muted-foreground">{item.subtitle}</span>
		</span>
		<span class="shrink-0 font-mono text-xs text-muted-foreground">{item.meta}</span>
	</a>
{/snippet}

<section class="min-w-0 rounded-xl border p-3" aria-label={title}>
	<h2 class="px-2 pb-2 text-sm font-semibold">{title} ({count})</h2>
	{#each items.slice(0, 3) as item (item.key)}
		{@render row(item)}
	{:else}
		<p class="px-2 pb-2 text-sm text-muted-foreground">{empty}</p>
	{/each}
	{#if items.length > 3}
		<Button
			variant="ghost"
			size="sm"
			onclick={() => {
				pageNumber = 1;
				open = true;
			}}
		>
			View all
		</Button>
	{/if}
</section>

<Sheet.Root bind:open>
	<Sheet.Content side="right" class="overflow-y-auto data-[side=right]:sm:max-w-lg">
		<Sheet.Header>
			<Sheet.Title>{title} ({count})</Sheet.Title>
		</Sheet.Header>
		<div class="flex flex-col gap-1 px-2 pb-4">
			{#each items.slice((pageNumber - 1) * PAGE_SIZE, pageNumber * PAGE_SIZE) as item (item.key)}
				{@render row(item)}
			{/each}
			<div class="px-2 pt-2">
				<Pager
					page={pageNumber}
					size={PAGE_SIZE}
					total={items.length}
					onchange={(p) => (pageNumber = p)}
				/>
			</div>
		</div>
	</Sheet.Content>
</Sheet.Root>
