<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import Check from '@lucide/svelte/icons/check';
	import ChevronsUpDown from '@lucide/svelte/icons/chevrons-up-down';
	import Plus from '@lucide/svelte/icons/plus';
	import LoadState from '#lib/components/app/shared/LoadState.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as Sheet from '#lib/components/ui/sheet/index.js';
	import { can } from '#lib/session.svelte.js';
	import { lastViewId, views } from '#lib/views.svelte.js';

	let open = $state(false);

	const currentId = $derived(page.params.viewId ?? lastViewId());
	const current = $derived(views.data?.find((view) => view.public_id === currentId));

	$effect(() => {
		void views.reload();
	});

	function pick(viewId: string) {
		open = false;
		const tab = page.route.id?.match(/\[viewId\]\/(notifications|settings)$/)?.[1];
		const params = { viewId };
		if (tab === 'notifications') void goto(resolve('/views/[viewId]/notifications', params));
		else if (tab === 'settings') void goto(resolve('/views/[viewId]/settings', params));
		else void goto(resolve('/views/[viewId]', params));
	}
</script>

<Button variant="outline" class="min-w-0" onclick={() => (open = true)}>
	<span class="max-w-40 truncate">{current?.name ?? 'Views'}</span>
	<ChevronsUpDown />
</Button>

<Sheet.Root bind:open>
	<Sheet.Content side="right" class="overflow-y-auto">
		<Sheet.Header>
			<Sheet.Title>Views</Sheet.Title>
			<Sheet.Description>Choose which services to watch.</Sheet.Description>
		</Sheet.Header>
		<div class="flex flex-col gap-2 px-4 pb-4">
			{#if can('views:manage')}
				<Button
					variant="outline"
					class="hidden sm:inline-flex"
					href={resolve('/views/new')}
					onclick={() => (open = false)}
				>
					<Plus /> New view
				</Button>
			{/if}
			{#if !views.data}
				<LoadState error={views.error} onretry={views.reload} />
			{:else}
				{#each views.data as view (view.public_id)}
					<button
						type="button"
						class="flex items-start justify-between gap-2 rounded-lg border border-transparent p-3 text-left hover:bg-muted aria-[current=true]:border-input aria-[current=true]:bg-muted"
						aria-current={view.public_id === currentId}
						onclick={() => pick(view.public_id)}
					>
						<span class="min-w-0">
							<span class="block truncate font-medium">{view.name}</span>
							<span class="block text-sm text-muted-foreground">{view.description}</span>
						</span>
						{#if view.public_id === currentId}<Check class="size-4 shrink-0" />{/if}
					</button>
				{/each}
			{/if}
		</div>
	</Sheet.Content>
</Sheet.Root>
