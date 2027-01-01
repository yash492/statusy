<script lang="ts">
	import { resolve } from '$app/paths';
	import type { Day } from '#lib/api.js';
	import { cn } from '#lib/utils.js';

	let { days, viewId }: { days: Day[]; viewId: string } = $props();

	const labels: Record<Day['status'], string> = {
		up: 'No new incidents',
		partial: 'Partly affected',
		down: 'Down',
		no_data: 'No data'
	};
	const colors: Record<Day['status'], string> = {
		up: 'bg-success',
		partial: 'bg-warning',
		down: 'bg-destructive',
		no_data: 'bg-muted-foreground/30'
	};

	// Days are UTC dates, so they must not shift to the visitor's time zone.
	const dayFormat = new Intl.DateTimeFormat(undefined, { dateStyle: 'full', timeZone: 'UTC' });
	const dateOf = (day: Day) => dayFormat.format(new Date(day.date));

	let root: HTMLElement;
	let bars: HTMLElement;
	let open = $state(false);
	/** The day last shown, which is also the one Tab lands on. */
	let current = $state('');
	/** Middle of its bar, as a percentage of the width. */
	let center = $state(0);
	const shown = $derived(days.find((day) => day.date === current) ?? days[days.length - 1]);

	function show(day: Day, bar: HTMLElement) {
		const box = bars.getBoundingClientRect();
		const at = bar.getBoundingClientRect();
		center = (100 * (at.left + at.width / 2 - box.left)) / box.width;
		current = day.date;
		open = true;
	}

	function onkeydown(event: KeyboardEvent) {
		// Phones hide the older bars.
		const visible = [...bars.children].filter((bar) => bar.clientWidth > 0) as HTMLElement[];
		const at = visible.indexOf(event.target as HTMLElement);
		const next = {
			ArrowLeft: Math.max(0, at - 1),
			ArrowRight: Math.min(visible.length - 1, at + 1),
			Home: 0,
			End: visible.length - 1
		}[event.key];
		if (next === undefined) return;
		event.preventDefault();
		visible[next].focus();
	}

	/** The bars in words, for screen readers. */
	const summary = $derived.by(() => {
		const count = (state: Day['status']) => days.filter((day) => day.status === state).length;
		return `Last ${days.length} days: ${count('down')} down, ${count('partial')} partly affected, ${count('up')} without new incidents, ${count('no_data')} with no data`;
	});
</script>

<svelte:window
	onkeydown={(event) => event.key === 'Escape' && (open = false)}
	onpointerdown={(event) => !root.contains(event.target as Node) && (open = false)}
/>

<div
	bind:this={root}
	class="relative"
	role="group"
	aria-label={summary}
	onpointerleave={(event) => event.pointerType === 'mouse' && (open = false)}
	onfocusout={(event) => {
		if (event.relatedTarget && !root.contains(event.relatedTarget as Node)) open = false;
	}}
>
	<!-- Phones show the last 30 days; 90 bars would be too thin to read. -->
	<div bind:this={bars} class="flex h-9">
		{#each days as day, i (day.date)}
			<!-- The padding is part of the button, so there are no gaps to fall into. -->
			<button
				type="button"
				class={cn(
					'group min-w-0 flex-1 px-[0.5px] outline-none sm:px-px',
					i < days.length - 30 && 'hidden sm:block'
				)}
				tabindex={day.date === shown.date ? 0 : -1}
				aria-expanded={open && day.date === shown.date}
				aria-label="{dateOf(day)}: {[labels[day.status], ...day.incidents.map((i) => i.title)].join(
					', '
				)}"
				onpointerenter={(event) => event.pointerType === 'mouse' && show(day, event.currentTarget)}
				onfocus={(event) => show(day, event.currentTarget)}
				onclick={(event) => show(day, event.currentTarget)}
				{onkeydown}
			>
				<span
					class={cn(
						'block h-full rounded-sm group-focus-visible:ring-2 group-focus-visible:ring-ring',
						colors[day.status],
						open && day.date === shown.date && 'brightness-75'
					)}
				></span>
			</button>
		{/each}
	</div>

	{#if open}
		<!-- The top padding bridges the gap, so the pointer can move from a bar to the links. -->
		<div
			class="absolute top-full z-50 w-72 max-w-full pt-1.5"
			style:left="clamp(0px, {center}% - 9rem, max(0px, 100% - 18rem))"
		>
			<div
				class="max-h-64 overflow-y-auto rounded-md bg-popover p-3 text-sm text-popover-foreground shadow-md ring-1 ring-foreground/10"
			>
				<p class="font-medium">
					{dateOf(shown)} <span class="font-normal text-muted-foreground">UTC</span>
				</p>
				<p class="flex items-center gap-1.5 text-muted-foreground">
					<span class={cn('size-2 rounded-full', colors[shown.status])}></span>
					{labels[shown.status]}
				</p>
				{#if shown.incidents.length}
					<ul class="mt-2 space-y-1.5 border-t pt-2">
						{#each shown.incidents as incident (incident.id)}
							<li>
								<a
									class="wrap-anywhere underline-offset-4 hover:underline"
									href={resolve('/views/[viewId]/incidents/[incidentId]', {
										viewId,
										incidentId: String(incident.id)
									})}>{incident.title}</a
								>
							</li>
						{/each}
					</ul>
				{/if}
			</div>
		</div>
	{/if}
</div>
