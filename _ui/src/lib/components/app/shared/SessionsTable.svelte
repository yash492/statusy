<script lang="ts">
	import type { Snippet } from 'svelte';
	import type { Session } from '#lib/api.js';
	import { Badge } from '#lib/components/ui/badge/index.js';
	import * as Table from '#lib/components/ui/table/index.js';
	import { formatDateTime } from '#lib/format.js';

	let { sessions, action }: { sessions: Session[]; action?: Snippet<[Session]> } = $props();
</script>

<Table.Root>
	<Table.Header class="hidden md:table-header-group">
		<Table.Row>
			<Table.Head>Device</Table.Head>
			<Table.Head class="hidden md:table-cell">IP address</Table.Head>
			<Table.Head class="hidden md:table-cell">Signed in</Table.Head>
			<Table.Head class="hidden md:table-cell">Last active</Table.Head>
			{#if action}<Table.Head><span class="sr-only">Actions</span></Table.Head>{/if}
		</Table.Row>
	</Table.Header>
	<Table.Body>
		{#each sessions as item (item.id)}
			<Table.Row>
				<Table.Cell class="whitespace-normal">
					{item.browser || 'Unknown browser'} on {item.os || 'unknown OS'}
					{#if item.is_current}
						<Badge variant="secondary" class="ml-2">This device</Badge>
					{/if}
					<div class="mt-1 text-xs text-muted-foreground md:hidden">
						<p class="font-mono wrap-anywhere">{item.ip}</p>
						<p>Signed in: {formatDateTime(item.created_at)}</p>
						<p>Last active: {formatDateTime(item.last_active ?? item.created_at)}</p>
					</div>
				</Table.Cell>
				<Table.Cell class="hidden font-mono md:table-cell">{item.ip}</Table.Cell>
				<Table.Cell class="hidden font-mono md:table-cell">
					{formatDateTime(item.created_at)}
				</Table.Cell>
				<Table.Cell class="hidden font-mono md:table-cell">
					{formatDateTime(item.last_active ?? item.created_at)}
				</Table.Cell>
				{#if action}
					<Table.Cell class="text-right">{@render action(item)}</Table.Cell>
				{/if}
			</Table.Row>
		{/each}
	</Table.Body>
</Table.Root>
