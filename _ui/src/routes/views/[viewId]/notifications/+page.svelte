<script lang="ts">
	import { onMount } from 'svelte';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import Plus from '@lucide/svelte/icons/plus';
	import { api } from '#lib/api.js';
	import LoadState from '#lib/components/app/shared/LoadState.svelte';
	import NoAccess from '#lib/components/app/shared/NoAccess.svelte';
	import ViewHeader from '#lib/components/app/views/ViewHeader.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as Empty from '#lib/components/ui/empty/index.js';
	import { formatDateTime } from '#lib/format.js';
	import { notificationTypes } from '#lib/notification-types.js';
	import { resource } from '#lib/resource.svelte.js';
	import { can } from '#lib/session.svelte.js';
	import { views } from '#lib/views.svelte.js';

	const viewId = page.params.viewId!;
	const view = $derived(views.data!.find((v) => v.public_id === viewId)!);

	const list = resource(async () => (await api.notifications(viewId)).notifications);
	onMount(() => {
		if (can('notifications:get')) void list.reload();
	});

	const label = (type: string) => notificationTypes.find((t) => t.value === type)?.label ?? type;
</script>

<ViewHeader {view}>
	{#snippet actions()}
		{#if can('notifications:manage')}
			<Button
				href={resolve('/views/[viewId]/notifications/[notificationId]', {
					viewId,
					notificationId: 'new'
				})}
			>
				<Plus /> Add notification
			</Button>
		{/if}
	{/snippet}
</ViewHeader>

{#if !can('notifications:get')}
	<NoAccess what="notifications" />
{:else if !list.data}
	<LoadState error={list.error} onretry={list.reload} />
{:else if list.data.length === 0}
	<Empty.Root class="border">
		<Empty.Header>
			<Empty.Title>No notifications</Empty.Title>
			<Empty.Description>Send this view's alerts to Slack, PagerDuty and more.</Empty.Description>
		</Empty.Header>
	</Empty.Root>
{:else}
	<ul class="divide-y rounded-xl border">
		{#each list.data as item (item.id)}
			<li class="flex items-center gap-3 p-3">
				<div class="min-w-0 flex-1">
					<p class="truncate font-medium">{item.name}</p>
					<p class="text-sm text-muted-foreground">
						{label(item.type)} · added {formatDateTime(item.created_at)}
					</p>
				</div>
				{#if can('notifications:manage')}
					<Button
						variant="outline"
						size="sm"
						href={resolve('/views/[viewId]/notifications/[notificationId]', {
							viewId,
							notificationId: String(item.id)
						})}
					>
						Edit
					</Button>
				{/if}
			</li>
		{/each}
	</ul>
{/if}
