<script lang="ts">
	import { onMount } from 'svelte';
	import { toast } from 'svelte-sonner';
	import { api, errorMessage, type Session } from '#lib/api.js';
	import PasskeysCard from '#lib/components/app/profile/PasskeysCard.svelte';
	import PasswordForm from '#lib/components/app/profile/PasswordForm.svelte';
	import TotpCard from '#lib/components/app/profile/TotpCard.svelte';
	import ConfirmDialog from '#lib/components/app/shared/ConfirmDialog.svelte';
	import FormError from '#lib/components/app/shared/FormError.svelte';
	import LoadState from '#lib/components/app/shared/LoadState.svelte';
	import Page from '#lib/components/app/shared/Page.svelte';
	import SessionsTable from '#lib/components/app/shared/SessionsTable.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as Card from '#lib/components/ui/card/index.js';
	import * as Empty from '#lib/components/ui/empty/index.js';
	import * as Field from '#lib/components/ui/field/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { resource } from '#lib/resource.svelte.js';
	import { session, signOut } from '#lib/session.svelte.js';

	const sessions = resource(async () => (await api.mySessions()).sessions);
	const status = resource(() => api.authStatus());
	onMount(() => {
		void sessions.reload();
		void status.reload();
	});

	let name = $state(session.me?.name ?? '');
	let busy = $state(false);
	let error = $state('');
	let revoking = $state<Session>();

	async function saveName(event: SubmitEvent) {
		event.preventDefault();
		busy = true;
		error = '';
		try {
			session.me = await api.updateProfile(name.trim());
			name = session.me.name;
			toast.success('Profile saved.');
		} catch (e) {
			error = errorMessage(e);
		} finally {
			busy = false;
		}
	}

	async function revoke(id: string) {
		try {
			await api.endMySession(id);
		} finally {
			// Also after a failure: the session may already be gone.
			void sessions.reload();
		}
	}
</script>

<Page title="Profile" description="Your account, sign-in methods and sessions.">
	<Card.Root>
		<Card.Header>
			<Card.Title><h2>Account</h2></Card.Title>
			<Card.Description>{session.me?.email} · {session.me?.role.name}</Card.Description>
		</Card.Header>
		<Card.Content>
			<form class="max-w-sm" onsubmit={saveName}>
				<Field.Group>
					<FormError message={error} />
					<Field.Field>
						<Field.Label for="name">Name</Field.Label>
						<Input id="name" autocomplete="name" required bind:value={name} />
					</Field.Field>
					<div>
						<Button type="submit" disabled={busy}>
							{#if busy}<Spinner />{/if}
							Save
						</Button>
					</div>
				</Field.Group>
			</form>
		</Card.Content>
	</Card.Root>

	<!-- Which sign-in methods apply depends on the server's settings. -->
	{#if status.error}
		<LoadState error={status.error} onretry={status.reload} />
	{/if}

	{#if session.me?.has_password && status.data?.password_login_enabled}
		<Card.Root>
			<Card.Header>
				<Card.Title><h2>Password</h2></Card.Title>
				<Card.Description>Changing it signs out your other sessions.</Card.Description>
			</Card.Header>
			<Card.Content>
				<div class="max-w-sm">
					<PasswordForm onchanged={sessions.reload} />
				</div>
			</Card.Content>
		</Card.Root>
	{/if}

	{#if session.me?.has_password && status.data?.password_login_enabled}
		<TotpCard />
	{/if}
	{#if status.data?.passkeys_enabled}
		<PasskeysCard />
	{/if}

	<Card.Root>
		<Card.Header>
			<Card.Title><h2>Sessions</h2></Card.Title>
			<Card.Description>Where you are signed in.</Card.Description>
		</Card.Header>
		<Card.Content>
			{#if !sessions.data || sessions.error}
				<LoadState error={sessions.error} onretry={sessions.reload} />
			{:else if sessions.data.length === 0}
				<Empty.Root class="border">
					<Empty.Header><Empty.Title>No active sessions</Empty.Title></Empty.Header>
				</Empty.Root>
			{:else}
				<SessionsTable sessions={sessions.data}>
					{#snippet action(item)}
						{#if item.is_current}
							<Button
								variant="outline"
								size="sm"
								onclick={() => signOut().catch((e) => toast.error(errorMessage(e)))}
							>
								Sign out
							</Button>
						{:else}
							<Button variant="outline" size="sm" onclick={() => (revoking = item)}>Revoke</Button>
						{/if}
					{/snippet}
				</SessionsTable>
			{/if}
		</Card.Content>
	</Card.Root>
</Page>

{#if revoking}
	{@const id = revoking.id}
	<ConfirmDialog
		title="Revoke this session?"
		description="That device will have to sign in again."
		action="Revoke"
		onconfirm={() => revoke(id)}
		onclose={() => (revoking = undefined)}
	/>
{/if}
