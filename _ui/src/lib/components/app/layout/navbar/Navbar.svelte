<script lang="ts">
	import { asset, resolve } from '$app/paths';
	import AccountMenu from './AccountMenu.svelte';
</script>

<nav class="flex h-14 items-center justify-between gap-3 border-b px-4 sm:h-16">
	<div class="flex min-w-0 items-center gap-3">
		<a href={resolve('/')} class="flex shrink-0 items-center gap-1">
			<img height="32" width="32" src={asset('logos/statusy.svg')} alt="Statusy" />
			<p class="hidden text-lg font-bold sm:block">Statusy</p>
		</a>
	</div>
	<AccountMenu />
</nav>
