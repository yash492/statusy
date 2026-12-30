<script lang="ts">
	import { onMount } from 'svelte';
	import { page } from '$app/state';
	import { api } from '#lib/api.js';
	import LoadState from '#lib/components/app/shared/LoadState.svelte';
	import Detail from '#lib/components/app/views/Detail.svelte';
	import EventDetail from '#lib/components/app/views/EventDetail.svelte';
	import { formatDateTime, formatDuration, isResolved, statusLabel } from '#lib/format.js';
	import { poll } from '#lib/poll.js';
	import { resource } from '#lib/resource.svelte.js';

	const incident = resource(() => api.incident(Number(page.params.incidentId)));
	onMount(() => poll(incident.reload));
</script>

{#if !incident.data}
	<LoadState error={incident.error} onretry={incident.reload} />
{:else}
	{@const data = incident.data}
	<EventDetail event={data} source={data.incident_url}>
		{#snippet details()}
			<Detail label="Started" value={formatDateTime(data.provider_created_at)} />
			<Detail
				label="Duration"
				value={isResolved(data.status) && !data.resolved_at
					? 'Unknown'
					: formatDuration(data.provider_created_at, data.resolved_at) +
						(data.resolved_at ? '' : ' (ongoing)')}
			/>
			<Detail label="Impact" value={data.impact ? statusLabel(data.impact) : 'Not given'} />
		{/snippet}
	</EventDetail>
{/if}
