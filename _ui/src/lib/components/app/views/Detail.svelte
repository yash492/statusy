<script lang="ts">
	let { label, value }: { label: string; value: string } = $props();
</script>

<div>
	<dt class="text-xs text-muted-foreground">{label}</dt>
	<dd class="mt-1 text-sm">{value}</dd>
</div>
