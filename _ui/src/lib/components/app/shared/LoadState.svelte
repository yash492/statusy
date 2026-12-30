<script lang="ts">
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import FormError from './FormError.svelte';

	/** What a list shows before it has data: the error with a retry, or placeholder rows. */
	let { error, onretry }: { error: string; onretry: () => void } = $props();
</script>

{#if error}
	<div class="flex flex-col items-start gap-3">
		<FormError message={error} />
		<Button variant="outline" size="sm" onclick={onretry}>Try again</Button>
	</div>
{:else}
	<div class="flex flex-col gap-2" role="status" aria-label="Loading">
		<Skeleton class="h-10 w-full" />
		<Skeleton class="h-10 w-full" />
		<Skeleton class="h-10 w-full" />
	</div>
{/if}
