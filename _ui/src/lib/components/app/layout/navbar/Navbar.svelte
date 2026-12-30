<script>
	import Button from '#lib/components/ui/button/button.svelte';
	import ChevronsUpDown from '@lucide/svelte/icons/chevrons-up-down';
	import ListViewDrawer from './ListViewDrawer.svelte';

	let openViewDrawer = $state(false);
</script>

<nav class="flex h-16 justify-between border-b-2 px-3">
	<div>
		<div class="flex h-16 items-center gap-3">
			<div class="flex items-center gap-1">
				<img height="32" width="32" src="/logos/statusy.svg" alt="Statusy" />
				<p class="text-lg font-bold">Statusy</p>
			</div>
			<p>/</p>
			<Button variant="outline" class="cursor-pointer" onclick={() => (openViewDrawer = true)}
				>Default View <ChevronsUpDown /></Button
			>
		</div>
	</div>
	<p class="h-16 items-center">Account Info</p>
</nav>

<ListViewDrawer bind:open={openViewDrawer} />
