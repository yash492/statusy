<script lang="ts">
	import * as Field from '#lib/components/ui/field/index.js';
	import { Input } from '#lib/components/ui/input/index.js';

	let { name = $bindable(), description = $bindable() }: { name: string; description: string } =
		$props();
</script>

<Field.Field>
	<Field.Label for="view-name">Name</Field.Label>
	<Input id="view-name" autocomplete="off" required bind:value={name} />
</Field.Field>
<Field.Field>
	<Field.Label for="view-description">Description</Field.Label>
	<textarea
		id="view-description"
		rows="3"
		class="w-full rounded-md border-input bg-input/30 text-sm"
		bind:value={description}></textarea>
	<Field.Description>Shown under the name in the view switcher and header.</Field.Description>
</Field.Field>
