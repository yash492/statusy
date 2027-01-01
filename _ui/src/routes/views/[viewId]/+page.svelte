<script lang="ts">
	import { onMount } from 'svelte';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import MoreHorizontal from '@lucide/svelte/icons/more-horizontal';
	import Plus from '@lucide/svelte/icons/plus';
	import Search from '@lucide/svelte/icons/search';
	import { toast } from 'svelte-sonner';
	import { api, type ViewServiceRow } from '#lib/api.js';
	import ConfirmDialog from '#lib/components/app/shared/ConfirmDialog.svelte';
	import FormError from '#lib/components/app/shared/FormError.svelte';
	import LoadState from '#lib/components/app/shared/LoadState.svelte';
	import EventPanel, { type PanelItem } from '#lib/components/app/views/EventPanel.svelte';
	import Monogram from '#lib/components/app/views/Monogram.svelte';
	import Pager from '#lib/components/app/views/Pager.svelte';
	import StatusDot from '#lib/components/app/views/StatusDot.svelte';
	import UptimeInfo from '#lib/components/app/views/UptimeInfo.svelte';
	import ViewHeader from '#lib/components/app/views/ViewHeader.svelte';
	import { Badge } from '#lib/components/ui/badge/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import * as Empty from '#lib/components/ui/empty/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { lastDays, formatDateTime, formatDuration } from '#lib/format.js';
	import { poll } from '#lib/poll.js';
	import { resource } from '#lib/resource.svelte.js';
	import { can } from '#lib/session.svelte.js';
	import { cn } from '#lib/utils.js';
	import { views } from '#lib/views.svelte.js';

	// The layout remounts this page when the view changes, and only renders it once the view is known.
	const viewId = page.params.viewId!;
	const view = $derived(views.data!.find((v) => v.public_id === viewId)!);
	const PAGE_SIZE = 20;

	let search = $state('');
	let pageNumber = $state(1);
	let removing = $state<ViewServiceRow>();

	const overview = resource(() => api.overview(viewId));
	const services = resource(async () => {
		const get = () => api.viewServices(viewId, { page_number: pageNumber, search: search.trim() });
		const result = await get();
		// The last service on the last page was removed: go back to the new last page.
		if (result.services.length || pageNumber === 1) return result;
		pageNumber = Math.max(1, Math.ceil(result.total_count / PAGE_SIZE));
		return get();
	});
	onMount(() =>
		poll(() => {
			void overview.reload();
			void services.reload();
		})
	);

	let searchTimer: ReturnType<typeof setTimeout>;
	function onSearch() {
		clearTimeout(searchTimer);
		searchTimer = setTimeout(() => {
			pageNumber = 1;
			void services.reload();
		}, 250);
	}

	function goToPage(next: number) {
		pageNumber = next;
		void services.reload();
	}

	/** One row per service: down services' latest incident, newest first. */
	const incidents = $derived.by((): PanelItem[] => {
		const all = overview.data?.active_incidents ?? [];
		const byService = Map.groupBy(all, (incident) => incident.service.id);
		return [...byService.values()].map((list) => {
			const [latest] = list;
			const ids = { viewId, serviceId: String(latest.service.id) };
			return {
				key: String(latest.service.id),
				title: latest.title,
				subtitle: latest.service.name + (list.length > 1 ? ` · +${list.length - 1} more` : ''),
				meta: formatDuration(latest.started_at),
				tone: latest.service_status === 'partial' ? 'warning' : 'down',
				href:
					list.length > 1
						? resolve('/views/[viewId]/services/[serviceId]', ids)
						: resolve('/views/[viewId]/incidents/[incidentId]', {
								viewId,
								incidentId: String(latest.id)
							})
			};
		});
	});

	const maintenances = $derived(
		(overview.data?.upcoming_maintenances ?? []).map((m): PanelItem => {
			const started = new Date(m.starts_at).getTime() <= Date.now();
			return {
				key: String(m.id),
				title: m.title,
				subtitle: m.service.name + (started ? ' · in progress' : ''),
				meta: started
					? `ends in ${formatDuration(new Date().toISOString(), m.ends_at)}`
					: formatDateTime(m.starts_at),
				tone: started ? 'info' : 'muted',
				href: resolve('/views/[viewId]/maintenances/[maintenanceId]', {
					viewId,
					maintenanceId: String(m.id)
				})
			};
		})
	);

	async function remove(service: ViewServiceRow) {
		await api.removeViewService(viewId, service.id);
		toast.success(`${service.name} removed.`);
		void overview.reload();
		void services.reload();
	}
</script>

<ViewHeader {view}>
	{#snippet pill()}
		{#if overview.data?.total_count}
			{@const { down_count, partial_count, up_count, total_count } = overview.data}
			<Badge variant={down_count ? 'destructive' : 'outline'}>
				{down_count ? `${down_count} down · ` : ''}{partial_count
					? `${partial_count} partial · `
					: ''}{up_count} of {total_count} up
			</Badge>
		{/if}
	{/snippet}
	{#snippet actions()}
		{#if can('views:manage')}
			<Button
				class="hidden sm:inline-flex"
				href={resolve('/views/[viewId]/add-service', { viewId })}
			>
				<Plus /> Add service
			</Button>
		{/if}
	{/snippet}
</ViewHeader>

{#if overview.data && overview.data.total_count === 0}
	<Empty.Root class="border">
		<Empty.Header>
			<Empty.Title>No services yet</Empty.Title>
			<Empty.Description>
				{can('views:manage')
					? 'Add the providers this view depends on.'
					: 'Nothing has been added to this view yet.'}
				<span class="sm:hidden">Services are added from a computer.</span>
			</Empty.Description>
		</Empty.Header>
		{#if can('views:manage')}
			<Empty.Content class="hidden sm:flex">
				<Button href={resolve('/views/[viewId]/add-service', { viewId })}>
					<Plus /> Add service
				</Button>
			</Empty.Content>
		{/if}
	</Empty.Root>
{:else}
	{#if overview.data}
		<FormError message={overview.error} />
		<div class="grid gap-3 md:grid-cols-2">
			<EventPanel
				title="Active incidents"
				items={incidents}
				count={overview.data.active_incidents.length}
				empty="No active incidents."
			/>
			<EventPanel
				title="Upcoming maintenance"
				items={maintenances}
				count={maintenances.length}
				empty="Nothing scheduled in the next 14 days."
			/>
		</div>
	{:else}
		<LoadState error={overview.error} onretry={overview.reload} />
	{/if}

	<div class="flex items-end gap-3">
		<div class="relative flex-1 sm:max-w-xs">
			<Search class="absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground" />
			<Input
				type="search"
				class="pl-9"
				placeholder="Search services"
				aria-label="Search services"
				bind:value={search}
				oninput={onSearch}
			/>
		</div>
		<p class="ml-auto hidden items-center gap-1.5 text-sm text-muted-foreground sm:flex">
			Uptime <UptimeInfo />
		</p>
	</div>

	{#if !services.data}
		<LoadState error={services.error} onretry={services.reload} />
	{:else}
		<FormError message={services.error} />
		<ul class="divide-y rounded-xl border">
			{#each services.data.services as service (service.id)}
				<li class="flex items-center gap-2 pr-2">
					<a
						href={resolve('/views/[viewId]/services/[serviceId]', {
							viewId,
							serviceId: String(service.id)
						})}
						class="flex min-w-0 flex-1 items-center gap-3 p-3 hover:bg-muted/50"
					>
						<Monogram name={service.name} slug={service.slug} />
						<span class="min-w-0 flex-1">
							<span class="block truncate font-medium">{service.name}</span>
							{#if service.monitor_incidents && service.last_incident}
								<span
									class={cn(
										'block truncate text-sm',
										service.status === 'down' ? 'text-destructive' : 'text-muted-foreground'
									)}>{service.last_incident}</span
								>
							{:else if service.monitor_scheduled_maintenances && service.upcoming_maintenance}
								<span class="block truncate text-sm text-muted-foreground">
									{service.upcoming_maintenance}
								</span>
							{/if}
						</span>
						<StatusDot status={service.status} />
						<span class="hidden w-20 text-right text-muted-foreground sm:block">
							{#if service.status === 'no_data'}
								–
							{:else}
								<span class="block font-mono text-sm">{service.uptime_90d.toFixed(2)}%</span>
								<span class="block text-xs">{lastDays(service.uptime_days)}</span>
							{/if}
						</span>
					</a>
					{#if can('views:manage')}
						<div class="hidden sm:block">
							<DropdownMenu.Root>
								<DropdownMenu.Trigger>
									{#snippet child({ props })}
										<Button
											variant="ghost"
											size="icon-sm"
											aria-label="Actions for {service.name}"
											{...props}
										>
											<MoreHorizontal />
										</Button>
									{/snippet}
								</DropdownMenu.Trigger>
								<DropdownMenu.Content align="end">
									<DropdownMenu.Item>
										{#snippet child({ props })}
											<a
												href={resolve('/views/[viewId]/services/[serviceId]/edit', {
													viewId,
													serviceId: String(service.id)
												})}
												{...props}>Edit</a
											>
										{/snippet}
									</DropdownMenu.Item>
									<DropdownMenu.Separator />
									<DropdownMenu.Item variant="destructive" onSelect={() => (removing = service)}>
										Remove from view
									</DropdownMenu.Item>
								</DropdownMenu.Content>
							</DropdownMenu.Root>
						</div>
					{/if}
				</li>
			{:else}
				<li class="p-6 text-center text-sm text-muted-foreground">
					No services match “{search}”.
				</li>
			{/each}
		</ul>
		<Pager
			page={pageNumber}
			size={PAGE_SIZE}
			total={services.data.total_count}
			onchange={goToPage}
		/>
	{/if}
{/if}

{#if removing}
	{@const service = removing}
	<ConfirmDialog
		title="Remove {service.name} from {view.name}?"
		description="Its incident history is kept."
		action="Remove"
		onconfirm={() => remove(service)}
		onclose={() => (removing = undefined)}
	/>
{/if}
