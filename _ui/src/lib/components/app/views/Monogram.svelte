<script lang="ts">
	import { monogram } from '#lib/format.js';

	let { name }: { name: string } = $props();
</script>

<span
	class="flex size-9 shrink-0 items-center justify-center rounded-lg border bg-muted font-mono text-xs font-medium"
	aria-hidden="true"
>
	{monogram(name)}
</span>
