<script>
	import { resolve } from '$app/paths';
	import Button from '#lib/components/ui/button/button.svelte';
	import ChevronsUpDown from '@lucide/svelte/icons/chevrons-up-down';
	import AccountMenu from './AccountMenu.svelte';
	import ListViewDrawer from './ListViewDrawer.svelte';

	let openViewDrawer = $state(false);
</script>

<nav class="flex h-14 justify-between border-b-2 px-4 sm:h-16 sm:px-3">
	<div>
		<div class="flex h-full items-center gap-3">
			<a href={resolve('/')} class="flex items-center gap-1">
				<img height="32" width="32" src="/logos/statusy.svg" alt="Statusy" />
				<p class="text-lg font-bold">Statusy</p>
			</a>
			<p class="hidden sm:block">/</p>
			<!-- Phones only view status pages, so the switcher is left out. -->
			<div class="hidden sm:block">
				<Button variant="outline" class="cursor-pointer" onclick={() => (openViewDrawer = true)}
					>Default View <ChevronsUpDown /></Button
				>
			</div>
		</div>
	</div>
	<div class="flex items-center">
		<AccountMenu />
	</div>
</nav>

<ListViewDrawer bind:open={openViewDrawer} />
