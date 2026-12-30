<script lang="ts">
	import CopyField from '#lib/components/app/shared/CopyField.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as Dialog from '#lib/components/ui/dialog/index.js';

	/** Shown once, right after a token is made. */
	let { name, token, onclose }: { name: string; token: string; onclose: () => void } = $props();
</script>

<Dialog.Root open onOpenChange={(open) => !open && onclose()}>
	<Dialog.Content
		onInteractOutside={(e) => e.preventDefault()}
		onEscapeKeydown={(e) => e.preventDefault()}
	>
		<Dialog.Header>
			<Dialog.Title>Token for {name}</Dialog.Title>
			<Dialog.Description>Copy it now. It won't be shown again.</Dialog.Description>
		</Dialog.Header>
		<CopyField label="API token" value={token} />
		<p class="text-sm text-muted-foreground">
			Send it as <code>Authorization: Bearer &lt;token&gt;</code>.
		</p>
		<Dialog.Footer>
			<Button onclick={onclose}>Done</Button>
		</Dialog.Footer>
	</Dialog.Content>
</Dialog.Root>
