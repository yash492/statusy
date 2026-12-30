<script lang="ts">
	import { statusLabel } from '#lib/format.js';
	import { cn } from '#lib/utils.js';

	let { status, class: className }: { status: string; class?: string } = $props();

	const colors: Record<string, string> = {
		down: 'bg-destructive',
		investigating: 'bg-destructive',
		partial: 'bg-warning',
		identified: 'bg-warning',
		monitoring: 'bg-warning',
		up: 'bg-success',
		resolved: 'bg-success',
		postmortem: 'bg-success',
		completed: 'bg-success',
		in_progress: 'bg-info',
		verifying: 'bg-info'
	};
</script>

<span class={cn('inline-flex items-center gap-1.5 text-sm whitespace-nowrap', className)}>
	<span class={cn('size-2 rounded-full', colors[status] ?? 'bg-muted-foreground')}></span>
	{statusLabel(status)}
</span>
