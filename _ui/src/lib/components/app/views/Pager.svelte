<script lang="ts">
	import { Button } from '#lib/components/ui/button/index.js';

	let {
		page,
		size,
		total,
		onchange
	}: { page: number; size: number; total: number; onchange: (page: number) => void } = $props();
</script>

{#if total > size}
	<div class="flex items-center justify-between gap-3 text-sm text-muted-foreground">
		<p>{(page - 1) * size + 1}–{Math.min(page * size, total)} of {total}</p>
		<div class="flex gap-2">
			<Button variant="outline" size="sm" disabled={page <= 1} onclick={() => onchange(page - 1)}>
				Previous
			</Button>
			<Button
				variant="outline"
				size="sm"
				disabled={page * size >= total}
				onclick={() => onchange(page + 1)}
			>
				Next
			</Button>
		</div>
	</div>
{/if}
