<script lang="ts">
	import * as Empty from '#lib/components/ui/empty/index.js';

	let { what }: { what: string } = $props();
</script>

<Empty.Root class="border">
	<Empty.Header>
		<Empty.Title>No access</Empty.Title>
		<Empty.Description>Your role doesn't allow you to see {what}.</Empty.Description>
	</Empty.Header>
</Empty.Root>
