<script lang="ts">
	import { onMount } from 'svelte';
	import { page } from '$app/state';
	import { api, type MaintenanceDetail } from '#lib/api.js';
	import LoadState from '#lib/components/app/shared/LoadState.svelte';
	import Detail from '#lib/components/app/views/Detail.svelte';
	import EventDetail from '#lib/components/app/views/EventDetail.svelte';
	import { formatDateTime, formatDuration, statusLabel } from '#lib/format.js';
	import { poll } from '#lib/poll.js';
	import { resource } from '#lib/resource.svelte.js';

	const maintenance = resource(() => api.maintenance(Number(page.params.maintenanceId)));
	onMount(() => poll(maintenance.reload));

	/** How far through its window, from 0 to 100. */
	function progress({ starts_at, ends_at }: MaintenanceDetail): number {
		const start = new Date(starts_at).getTime();
		const length = new Date(ends_at).getTime() - start;
		return length > 0 ? Math.min(100, Math.max(0, ((Date.now() - start) / length) * 100)) : 0;
	}
</script>

{#if !maintenance.data}
	<LoadState error={maintenance.error} onretry={maintenance.reload} />
{:else}
	{@const data = maintenance.data}
	<EventDetail event={data} source={data.scheduled_maintenance_url}>
		{#snippet details()}
			<Detail
				label="Scheduled window"
				value="{formatDateTime(data.starts_at)} → {formatDateTime(data.ends_at)}"
			/>
			<Detail label="Length" value={formatDuration(data.starts_at, data.ends_at)} />
			<Detail
				label="Expected impact"
				value={data.impact ? statusLabel(data.impact) : 'Not given'}
			/>
			{#if progress(data) > 0 && progress(data) < 100}
				<div class="sm:col-span-3">
					<dt class="text-xs text-muted-foreground">Progress</dt>
					<dd class="mt-2 h-2 overflow-hidden rounded-full bg-muted">
						<div
							class="h-full bg-info"
							role="progressbar"
							aria-label="Maintenance progress"
							aria-valuemin="0"
							aria-valuemax="100"
							aria-valuenow={Math.round(progress(data))}
							style:width="{progress(data)}%"
						></div>
					</dd>
				</div>
			{/if}
		{/snippet}
	</EventDetail>
{/if}
