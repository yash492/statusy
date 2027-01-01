<script lang="ts">
	import { onMount } from 'svelte';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { api, type Day } from '#lib/api.js';
	import FormError from '#lib/components/app/shared/FormError.svelte';
	import LoadState from '#lib/components/app/shared/LoadState.svelte';
	import Crumbs from '#lib/components/app/views/Crumbs.svelte';
	import FeedsDialog from '#lib/components/app/views/FeedsDialog.svelte';
	import Monogram from '#lib/components/app/views/Monogram.svelte';
	import Pager from '#lib/components/app/views/Pager.svelte';
	import StatusDot from '#lib/components/app/views/StatusDot.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { formatDateTime, formatDuration, isResolved } from '#lib/format.js';
	import { poll } from '#lib/poll.js';
	import { resource } from '#lib/resource.svelte.js';
	import { can } from '#lib/session.svelte.js';
	import { views } from '#lib/views.svelte.js';
	import { cn } from '#lib/utils.js';

	const viewId = page.params.viewId!;
	const serviceId = Number(page.params.serviceId);
	const view = $derived(views.data!.find((v) => v.public_id === viewId)!);

	// The tab is in the URL, but changing it doesn't remount the page.
	const tab = $derived(
		page.url.searchParams.get('tab') === 'maintenance' ? 'maintenance' : 'incidents'
	);
	let pages = $state({ incidents: 1, maintenance: 1 });

	const status = resource(() => api.serviceStatus(viewId, serviceId));

	type Row = {
		key: number;
		href: string;
		title: string;
		when: string;
		length: string;
		status: string;
	};

	type Events = { tab: typeof tab; rows: Row[]; total: number };
	const events = resource(async (): Promise<Events> => {
		const shown = tab;
		const [config, current] = await Promise.all([
			api.viewService(viewId, serviceId),
			api.serviceStatus(viewId, serviceId)
		]);
		const params = {
			page_number: pages[shown],
			...(config.include_all_components
				? {}
				: {
						component_ids: config.component_ids,
						component_group_ids: config.component_group_ids
					})
		};

		if (shown === 'incidents') {
			const result = await api.incidents(current.service.slug, params);
			return {
				tab: shown,
				total: result.total_count,
				rows: result.incidents.map((i) => ({
					key: i.id,
					href: resolve('/views/[viewId]/incidents/[incidentId]', {
						viewId,
						incidentId: String(i.id)
					}),
					title: i.title,
					when: formatDateTime(i.provider_created_at),
					length:
						isResolved(i.status) && !i.resolved_at
							? ''
							: formatDuration(i.provider_created_at, i.resolved_at),
					status: i.status
				}))
			};
		}

		const result = await api.maintenances(current.service.slug, params);
		return {
			tab: shown,
			total: result.total_count,
			rows: result.scheduled_maintenances.map((m) => ({
				key: m.id,
				href: resolve('/views/[viewId]/maintenances/[maintenanceId]', {
					viewId,
					maintenanceId: String(m.id)
				}),
				title: m.title,
				when: formatDateTime(m.starts_at),
				length: formatDuration(m.starts_at, m.ends_at),
				status: m.status
			}))
		};
	});

	onMount(() => poll(status.reload));
	$effect(() => {
		void tab;
		return poll(events.reload);
	});

	/** The bars in words, for screen readers. */
	function summary(days: Day[]): string {
		const count = (state: Day['status']) => days.filter((day) => day.status === state).length;
		return `Last ${days.length} days: ${count('down')} down, ${count('partial')} partly affected, ${count('up')} without incidents, ${count('no_data')} with no data`;
	}

	function goToPage(next: number) {
		pages[tab] = next;
		void events.reload();
	}

	const base = $derived(
		resolve('/views/[viewId]/services/[serviceId]', { viewId, serviceId: String(serviceId) })
	);
</script>

<svelte:head><title>{status.data?.service.name ?? 'Service'} · Statusy</title></svelte:head>

{#if !status.data}
	<LoadState error={status.error} onretry={status.reload} />
{:else}
	{@const { service, uptime_90d, days } = status.data}
	<FormError message={status.error} />
	<Crumbs
		items={[
			{ label: view.name, href: resolve('/views/[viewId]', { viewId }) },
			{ label: service.name }
		]}
	/>

	<header class="flex items-center gap-3">
		<Monogram name={service.name} slug={service.slug} />
		<div class="min-w-0 flex-1">
			<h1 class="text-xl font-semibold wrap-anywhere">{service.name}</h1>
			<div class="flex flex-wrap items-center gap-x-3 text-sm text-muted-foreground">
				<StatusDot status={status.data.status} />
				<span
					>90-day uptime <span class="font-mono"
						>{status.data.status === 'no_data' ? '–' : `${uptime_90d.toFixed(2)}%`}</span
					></span
				>
			</div>
		</div>
		<FeedsDialog name={service.name} slug={service.slug} />
		{#if can('views:manage')}
			<Button
				variant="outline"
				class="hidden sm:inline-flex"
				href={resolve('/views/[viewId]/services/[serviceId]/edit', {
					viewId,
					serviceId: String(serviceId)
				})}
			>
				Edit
			</Button>
		{/if}
	</header>

	{#if status.data.status === 'no_data'}
		<p class="text-sm text-muted-foreground">Statusy has no data from this status page yet.</p>
	{/if}

	<section aria-label="Daily status, last 90 days">
		<!-- Phones show the last 30 days; 90 bars would be too thin to read. -->
		<div class="flex h-9 gap-px sm:gap-0.5" role="img" aria-label={summary(days)}>
			{#each days as day, i (day.date)}
				<span
					class={cn(
						'flex-1 rounded-sm',
						i < days.length - 30 && 'hidden sm:block',
						day.status === 'up' && 'bg-success',
						day.status === 'partial' && 'bg-warning',
						day.status === 'down' && 'bg-destructive',
						day.status === 'no_data' && 'bg-muted-foreground/30'
					)}
					title="{day.date}: {day.status === 'no_data' ? 'no data' : day.status}"
				></span>
			{/each}
		</div>
		<div class="mt-1 flex justify-between text-xs text-muted-foreground">
			<span><span class="sm:hidden">30</span><span class="hidden sm:inline">90</span> days ago</span
			>
			<span>Today</span>
		</div>
	</section>
{/if}

<nav aria-label="History" class="flex gap-4 border-b">
	{#each [{ id: 'incidents', label: 'Incidents', href: base }, { id: 'maintenance', label: 'Scheduled maintenance', href: `${base}?tab=maintenance` }] as item (item.id)}
		<!-- eslint-disable svelte/no-navigation-without-resolve -- built with resolve() in the script -->
		<a
			href={item.href}
			data-sveltekit-replacestate
			data-sveltekit-noscroll
			aria-current={tab === item.id ? 'page' : undefined}
			class="-mb-px border-b-2 border-transparent py-2 text-sm text-muted-foreground aria-[current=page]:border-foreground aria-[current=page]:text-foreground"
		>
			{item.label}
		</a>
		<!-- eslint-enable svelte/no-navigation-without-resolve -->
	{/each}
</nav>

{#if events.data?.tab !== tab}
	<LoadState error={events.error} onretry={events.reload} />
{:else}
	<FormError message={events.error} />
	<ul class="divide-y rounded-xl border">
		{#each events.data.rows as row (row.key)}
			<li>
				<!-- eslint-disable svelte/no-navigation-without-resolve -- built with resolve() in the script -->
				<a
					href={row.href}
					class="flex flex-col gap-1 p-3 hover:bg-muted/50 sm:flex-row sm:items-center sm:gap-4"
				>
					<span class="min-w-0 flex-1 font-medium wrap-anywhere">{row.title}</span>
					<span class="flex flex-wrap items-center gap-x-3 text-sm text-muted-foreground">
						<span class="font-mono">{row.when}</span>
						{#if row.length}<span class="font-mono">{row.length}</span>{/if}
						<StatusDot status={row.status} class="text-foreground sm:w-28" />
					</span>
				</a>
				<!-- eslint-enable svelte/no-navigation-without-resolve -->
			</li>
		{:else}
			<li class="p-6 text-center text-sm text-muted-foreground">
				{#if status.data?.status === 'no_data'}
					No data yet.
				{:else}
					{tab === 'incidents' ? 'No incidents.' : 'No scheduled maintenance.'}
				{/if}
			</li>
		{/each}
	</ul>
	<Pager page={pages[tab]} size={10} total={events.data.total} onchange={goToPage} />
{/if}
