<script lang="ts">
	import type { Snippet } from 'svelte';
	import { asset } from '$app/paths';
	import * as Card from '#lib/components/ui/card/index.js';

	let { title, description, children }: { title: string; description: string; children: Snippet } =
		$props();
</script>

<div class="flex min-h-dvh flex-col items-center justify-center gap-6 p-4">
	<div class="flex items-center gap-1">
		<img height="32" width="32" src={asset('logos/statusy.svg')} alt="" />
		<p class="text-lg font-bold">Statusy</p>
	</div>
	<Card.Root class="w-full max-w-sm">
		<Card.Header>
			<Card.Title><h1>{title}</h1></Card.Title>
			<Card.Description>{description}</Card.Description>
		</Card.Header>
		<Card.Content>
			{@render children()}
		</Card.Content>
	</Card.Root>
</div>
