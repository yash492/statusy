<script lang="ts">
	import Info from '@lucide/svelte/icons/info';
	import { Popover } from 'bits-ui';
	import type { Day } from '#lib/api.js';
	import { HISTORY_DAYS } from '#lib/format.js';

	/** With a service's history, the text also says what happened to that service. */
	let { uptimeDays, days }: { uptimeDays?: number; days?: Day[] } = $props();

	const affected = $derived(days?.filter((day) => day.incidents.length > 0).length ?? 0);
</script>

<Popover.Root>
	<Popover.Trigger
		openOnHover
		openDelay={100}
		closeDelay={100}
		aria-label="How uptime is counted"
		class="-m-1.5 inline-flex rounded-md p-1.5 align-middle text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
	>
		<Info class="size-3.5" />
	</Popover.Trigger>
	<Popover.Portal>
		<Popover.Content
			sideOffset={4}
			collisionPadding={16}
			onOpenAutoFocus={(event) => event.preventDefault()}
			class="z-50 w-80 max-w-[calc(100vw-2rem)] space-y-2 rounded-md bg-popover p-3 text-sm text-popover-foreground shadow-md ring-1 ring-foreground/10 outline-none"
		>
			<p class="font-medium">How uptime is counted</p>
			{#if uptimeDays && affected > 0}
				<p>
					Incidents started on {affected} of the {uptimeDays === 1
						? 'one day'
						: `${uptimeDays} days`} covered. Minor ones color a day but don't lower the percentage.
				</p>
			{:else}
				<p>Minor incidents color a day but don't lower the percentage.</p>
			{/if}
			<p class="text-muted-foreground">
				Every other incident counts for as long as it was open. A major one that affects only some
				component groups counts for that share.
			</p>
			{#if !uptimeDays}
				<p class="text-muted-foreground">
					It covers up to {HISTORY_DAYS} days, or fewer if Statusy's data starts later.
				</p>
			{:else if uptimeDays < HISTORY_DAYS}
				<p class="text-muted-foreground">
					Statusy has no earlier data for this service, so the gray days are left out.
				</p>
			{/if}
		</Popover.Content>
	</Popover.Portal>
</Popover.Root>
