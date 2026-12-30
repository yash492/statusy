<script lang="ts">
	import CircleAlert from '@lucide/svelte/icons/circle-alert';
	import * as Alert from '#lib/components/ui/alert/index.js';

	let { message }: { message: string } = $props();
</script>

{#if message}
	<Alert.Root variant="destructive">
		<CircleAlert />
		<Alert.Description>{message}</Alert.Description>
	</Alert.Root>
{/if}
