<script lang="ts">
	import { toast } from 'svelte-sonner';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as Field from '#lib/components/ui/field/index.js';
	import { Input } from '#lib/components/ui/input/index.js';

	/** Read-only unless `editable`. */
	let {
		label,
		value = $bindable(),
		editable = false
	}: { label: string; value: string; editable?: boolean } = $props();
	const id = $props.id();

	async function copy() {
		try {
			await navigator.clipboard.writeText(value);
			toast.success('Copied.');
		} catch {
			toast.error("Couldn't copy. Select the text instead.");
		}
	}
</script>

<Field.Field>
	<Field.Label for={id}>{label}</Field.Label>
	<div class="flex gap-2">
		{#if editable}
			<Input {id} class="font-mono" type="url" required bind:value />
		{:else}
			<Input {id} class="font-mono" readonly {value} onfocus={(e) => e.currentTarget.select()} />
		{/if}
		<Button variant="outline" onclick={copy}>Copy</Button>
	</div>
</Field.Field>
