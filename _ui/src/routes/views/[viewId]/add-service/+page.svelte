<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { toast } from 'svelte-sonner';
	import {
		api,
		type ServiceComponents,
		type Statuspage,
		type ViewServiceConfig
	} from '#lib/api.js';
	import LoadState from '#lib/components/app/shared/LoadState.svelte';
	import NoAccess from '#lib/components/app/shared/NoAccess.svelte';
	import Crumbs from '#lib/components/app/views/Crumbs.svelte';
	import Monogram from '#lib/components/app/views/Monogram.svelte';
	import ServiceForm from '#lib/components/app/views/ServiceForm.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { resource } from '#lib/resource.svelte.js';
	import { can } from '#lib/session.svelte.js';
	import { views } from '#lib/views.svelte.js';

	const viewId = page.params.viewId!;
	const view = $derived(views.data!.find((v) => v.public_id === viewId)!);
	const viewHref = resolve('/views/[viewId]', { viewId });

	let search = $state('');
	let picked = $state<Statuspage>();

	const results = resource(() => api.unconfiguredServices(viewId, search.trim()));
	const components = resource(async (): Promise<ServiceComponents | undefined> =>
		picked ? api.components(picked.slug) : undefined
	);
	onMount(() => void results.reload());

	let timer: ReturnType<typeof setTimeout>;
	function onSearch() {
		clearTimeout(timer);
		timer = setTimeout(() => void results.reload(), 250);
	}

	function pick(service: Statuspage) {
		picked = service;
		void components.reload();
	}

	async function add(config: ViewServiceConfig) {
		await api.addViewService(viewId, { ...config, service_id: picked!.id });
		toast.success(`${picked!.name} added.`);
		await goto(viewHref);
	}
</script>

<svelte:head><title>Add service · Statusy</title></svelte:head>

<Crumbs items={[{ label: view.name, href: viewHref }, { label: 'Add service' }]} />
<h1 class="text-xl font-semibold">Add service</h1>

{#if !can('views:manage')}
	<NoAccess what="this form" />
{:else}
	<div class="flex max-w-2xl flex-col gap-6">
		{#if picked}
			<div class="flex items-center gap-3 rounded-xl border p-3">
				<Monogram name={picked.name} slug={picked.slug} />
				<span class="min-w-0 flex-1 truncate font-medium">{picked.name}</span>
				<Button variant="outline" size="sm" onclick={() => (picked = undefined)}>Change</Button>
			</div>
			{#if components.data?.service_id === picked.id}
				{#key picked.id}
					<ServiceForm
						components={components.data}
						submit="Add service"
						cancelHref={viewHref}
						onsubmit={add}
					/>
				{/key}
			{:else}
				<LoadState error={components.error} onretry={components.reload} />
			{/if}
		{:else}
			<Input
				type="search"
				placeholder="Search status pages"
				aria-label="Search status pages"
				bind:value={search}
				oninput={onSearch}
			/>
			{#if !results.data}
				<LoadState error={results.error} onretry={results.reload} />
			{:else}
				<ul class="max-h-96 divide-y overflow-y-auto rounded-xl border">
					{#each results.data as service (service.id)}
						<li>
							<button
								type="button"
								class="flex w-full items-center gap-3 p-3 text-left hover:bg-muted"
								onclick={() => pick(service)}
							>
								<Monogram name={service.name} slug={service.slug} />
								{service.name}
							</button>
						</li>
					{:else}
						<li class="p-6 text-center text-sm text-muted-foreground">No status pages match.</li>
					{/each}
				</ul>
			{/if}
		{/if}
	</div>
{/if}
