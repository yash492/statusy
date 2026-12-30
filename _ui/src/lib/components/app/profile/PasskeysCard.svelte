<script lang="ts">
	import { onMount } from 'svelte';
	import { toast } from 'svelte-sonner';
	import { api, ApiError, errorMessage, type Passkey } from '#lib/api.js';
	import ConfirmDialog from '#lib/components/app/shared/ConfirmDialog.svelte';
	import FormError from '#lib/components/app/shared/FormError.svelte';
	import LoadState from '#lib/components/app/shared/LoadState.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as Card from '#lib/components/ui/card/index.js';
	import * as Field from '#lib/components/ui/field/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { formatDateTime } from '#lib/format.js';
	import { createPasskey, passkeysSupported } from '#lib/passkeys.js';
	import { resource } from '#lib/resource.svelte.js';
	import { refreshMe, session } from '#lib/session.svelte.js';

	const passkeys = resource(() => api.passkeys());
	onMount(() => void passkeys.reload());

	let name = $state('');
	let password = $state('');
	let error = $state('');
	let busy = $state(false);
	let removing = $state<Passkey>();

	async function add(event: SubmitEvent) {
		event.preventDefault();
		busy = true;
		error = '';
		try {
			const { publicKey } = await api.beginPasskey(password || undefined);
			const credential = await createPasskey(publicKey);
			await api.finishPasskey({ name: name.trim(), credential });
			name = password = '';
			toast.success('Passkey added.');
			void passkeys.reload();
		} catch (e) {
			if (e instanceof ApiError && e.status === 401) await refreshMe();
			error = errorMessage(e);
		} finally {
			busy = false;
		}
	}

	async function remove(passkey: Passkey) {
		await api.deletePasskey(passkey.id);
		toast.success('Passkey removed.');
		void passkeys.reload();
	}
</script>

<Card.Root>
	<Card.Header>
		<Card.Title><h2>Passkeys</h2></Card.Title>
		<Card.Description>Sign in with your device instead of a password.</Card.Description>
	</Card.Header>
	<Card.Content class="flex flex-col gap-4">
		{#if !passkeys.data || passkeys.error}
			<LoadState error={passkeys.error} onretry={passkeys.reload} />
		{:else if passkeys.data.length}
			<ul class="divide-y rounded-xl border">
				{#each passkeys.data as passkey (passkey.id)}
					<li class="flex items-center gap-3 p-3">
						<div class="min-w-0 flex-1">
							<p class="truncate font-medium">{passkey.name}</p>
							<p class="text-sm text-muted-foreground">
								Added {formatDateTime(passkey.created_at)} · last used
								{formatDateTime(passkey.last_used_at)}
							</p>
						</div>
						<Button variant="outline" size="sm" onclick={() => (removing = passkey)}>Remove</Button>
					</li>
				{/each}
			</ul>
		{:else}
			<p class="text-sm text-muted-foreground">No passkeys yet.</p>
		{/if}

		{#if passkeysSupported()}
			<form class="max-w-sm" onsubmit={add}>
				<Field.Group>
					<FormError message={error} />
					<Field.Field>
						<Field.Label for="passkey-name">Name</Field.Label>
						<Input
							id="passkey-name"
							placeholder="Work laptop"
							autocomplete="off"
							required
							bind:value={name}
						/>
					</Field.Field>
					{#if session.me?.has_password}
						<Field.Field>
							<Field.Label for="passkey-password">Current password</Field.Label>
							<Input
								id="passkey-password"
								type="password"
								autocomplete="current-password"
								required
								bind:value={password}
							/>
						</Field.Field>
					{/if}
					<div>
						<Button type="submit" disabled={busy || !name.trim()}>
							{#if busy}<Spinner />{/if}
							Add passkey
						</Button>
					</div>
				</Field.Group>
			</form>
		{:else}
			<p class="text-sm text-muted-foreground">This browser can't add passkeys.</p>
		{/if}
	</Card.Content>
</Card.Root>

{#if removing}
	{@const passkey = removing}
	<ConfirmDialog
		title="Remove {passkey.name}?"
		description="You won't be able to sign in with it."
		action="Remove"
		onconfirm={() => remove(passkey)}
		onclose={() => (removing = undefined)}
	/>
{/if}
