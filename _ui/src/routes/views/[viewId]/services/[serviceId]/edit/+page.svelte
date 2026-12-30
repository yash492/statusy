<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { toast } from 'svelte-sonner';
	import { api, type ViewServiceConfig } from '#lib/api.js';
	import LoadState from '#lib/components/app/shared/LoadState.svelte';
	import NoAccess from '#lib/components/app/shared/NoAccess.svelte';
	import Crumbs from '#lib/components/app/views/Crumbs.svelte';
	import ServiceForm from '#lib/components/app/views/ServiceForm.svelte';
	import { resource } from '#lib/resource.svelte.js';
	import { can } from '#lib/session.svelte.js';
	import { views } from '#lib/views.svelte.js';

	const viewId = page.params.viewId!;
	const serviceId = Number(page.params.serviceId);
	const view = $derived(views.data!.find((v) => v.public_id === viewId)!);
	const serviceHref = resolve('/views/[viewId]/services/[serviceId]', {
		viewId,
		serviceId: String(serviceId)
	});

	const data = resource(async () => {
		const [config, status] = await Promise.all([
			api.viewService(viewId, serviceId),
			api.serviceStatus(viewId, serviceId)
		]);
		return {
			config,
			service: status.service,
			components: await api.components(status.service.slug)
		};
	});
	onMount(() => void data.reload());

	async function save(config: ViewServiceConfig) {
		await api.updateViewService(viewId, serviceId, config);
		toast.success('Service saved.');
		await goto(serviceHref);
	}
</script>

<svelte:head><title>Edit service · Statusy</title></svelte:head>

{#if !can('views:manage')}
	<NoAccess what="this form" />
{:else if !data.data}
	<LoadState error={data.error} onretry={data.reload} />
{:else}
	<Crumbs
		items={[
			{ label: view.name, href: resolve('/views/[viewId]', { viewId }) },
			{ label: data.data.service.name, href: serviceHref },
			{ label: 'Edit' }
		]}
	/>
	<h1 class="text-xl font-semibold">Edit {data.data.service.name}</h1>
	<div class="max-w-2xl">
		<ServiceForm
			components={data.data.components}
			initial={data.data.config}
			submit="Save changes"
			cancelHref={serviceHref}
			onsubmit={save}
		/>
	</div>
{/if}
