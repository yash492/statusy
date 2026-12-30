<script lang="ts">
	import { onMount } from 'svelte';
	import { toast } from 'svelte-sonner';
	import { api, errorMessage, type User } from '#lib/api.js';
	import FormError from '#lib/components/app/shared/FormError.svelte';
	import LoadState from '#lib/components/app/shared/LoadState.svelte';
	import SessionsTable from '#lib/components/app/shared/SessionsTable.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { resource } from '#lib/resource.svelte.js';

	let {
		user,
		canEnd,
		blockedReason = 'Only a Super Admin can end these sessions.',
		onclose
	}: { user: User; canEnd: boolean; blockedReason?: string; onclose: () => void } = $props();

	const sessions = resource(async () => (await api.userSessions(user.id)).sessions);
	onMount(() => void sessions.reload());

	let busy = $state(false);
	let error = $state('');

	async function endAll() {
		busy = true;
		error = '';
		try {
			await api.endUserSessions(user.id);
			toast.success(`Signed out ${user.name} everywhere.`);
			onclose();
		} catch (e) {
			error = errorMessage(e);
		} finally {
			busy = false;
		}
	}
</script>

<Dialog.Root open onOpenChange={(open) => !open && onclose()}>
	<Dialog.Content class="max-h-[90dvh] overflow-y-auto sm:max-w-3xl">
		<Dialog.Header>
			<Dialog.Title>Sessions</Dialog.Title>
			<Dialog.Description>Where {user.name} is signed in.</Dialog.Description>
		</Dialog.Header>
		<FormError message={error} />
		{#if !canEnd}
			<p class="text-sm text-muted-foreground">{blockedReason}</p>
		{/if}
		{#if !sessions.data || sessions.error}
			<LoadState error={sessions.error} onretry={sessions.reload} />
		{:else if sessions.data.length === 0}
			<p class="text-sm text-muted-foreground">No active sessions.</p>
		{:else}
			<!-- min-w-0 lets the table scroll inside the dialog's grid. -->
			<div class="min-w-0">
				<SessionsTable sessions={sessions.data} />
			</div>
		{/if}
		<Dialog.Footer>
			<Button variant="outline" onclick={onclose}>Close</Button>
			<Button
				variant="destructive"
				disabled={!canEnd || busy || !sessions.data?.length}
				onclick={endAll}
			>
				{#if busy}<Spinner />{/if}
				End all sessions
			</Button>
		</Dialog.Footer>
	</Dialog.Content>
</Dialog.Root>
