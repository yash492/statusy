<script>
	import Button from '#lib/components/ui/button/button.svelte';
	import * as Sheet from '#lib/components/ui/sheet/index.ts';

	let { open = $bindable() } = $props();
</script>

<Sheet.Root bind:open>
	<Sheet.Content side="right">
		<Sheet.Header>
			<Sheet.Title>
				<div class="flex items-center justify-between">
					<p class="text-lg">Views</p>
					<Button class="mr-16 cursor-pointer">+ New View</Button>
				</div>
			</Sheet.Title>
			<Sheet.Description>Description</Sheet.Description>
		</Sheet.Header>
	</Sheet.Content>
</Sheet.Root>
