<script lang="ts">
	import { toast } from 'svelte-sonner';
	import { api, ApiError, errorMessage } from '#lib/api.js';
	import FormError from '#lib/components/app/shared/FormError.svelte';
	import { Badge } from '#lib/components/ui/badge/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as Card from '#lib/components/ui/card/index.js';
	import * as Field from '#lib/components/ui/field/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { refreshMe, session } from '#lib/session.svelte.js';
	import QrCode from '#lib/components/app/shared/QrCode.svelte';
	import CopyField from '#lib/components/app/shared/CopyField.svelte';

	const enabled = $derived(!!session.me?.totp_enabled);

	let password = $state('');
	let code = $state('');
	/** Held only while setting up; never stored or sent anywhere. */
	let setup = $state.raw<{ secret: string; otpauth_url: string }>();
	let error = $state('');
	let busy = $state(false);

	async function attempt(event: SubmitEvent, work: () => Promise<void>) {
		event.preventDefault();
		busy = true;
		error = '';
		try {
			await work();
		} catch (e) {
			// Sends us to the login page if it was the session that was rejected.
			if (e instanceof ApiError && e.status === 401) await refreshMe();
			error = errorMessage(e);
		} finally {
			busy = false;
		}
	}

	const start = (event: SubmitEvent) =>
		attempt(event, async () => {
			setup = await api.beginTotp(password);
			password = '';
		});

	const confirm = (event: SubmitEvent) =>
		attempt(event, async () => {
			await api.confirmTotp(code.replace(/\s/g, ''));
			setup = undefined;
			code = '';
			await refreshMe();
			toast.success('Two-factor authentication is on.');
		});

	const disable = (event: SubmitEvent) =>
		attempt(event, async () => {
			await api.disableTotp(password);
			password = '';
			await refreshMe();
			toast.success('Two-factor authentication is off.');
		});
</script>

<Card.Root>
	<Card.Header>
		<Card.Title>
			<h2 class="flex items-center gap-2">
				Two-factor authentication
				<Badge variant={enabled ? 'secondary' : 'outline'}>{enabled ? 'On' : 'Off'}</Badge>
			</h2>
		</Card.Title>
		<Card.Description>
			A code from an authenticator app, asked for when you sign in with your password.
		</Card.Description>
	</Card.Header>
	<Card.Content>
		{#if setup && !enabled}
			<form class="max-w-sm" onsubmit={confirm}>
				<Field.Group>
					<FormError message={error} />
					<p class="text-sm">Scan this with your authenticator app, then enter its code.</p>
					<QrCode value={setup.otpauth_url} label="QR code for your authenticator app" />
					<CopyField label="Or type this key" value={setup.secret} />
					<p class="text-sm">
						<!-- eslint-disable-next-line svelte/no-navigation-without-resolve -->
						<a class="underline" href={setup.otpauth_url}>Open in an authenticator app</a>
					</p>
					<Field.Field>
						<Field.Label for="totp-code">Code</Field.Label>
						<Input
							id="totp-code"
							inputmode="numeric"
							autocomplete="one-time-code"
							required
							bind:value={code}
						/>
					</Field.Field>
					<div class="flex gap-2">
						<Button type="submit" disabled={busy}>
							{#if busy}<Spinner />{/if}
							Turn on
						</Button>
						<Button
							variant="outline"
							onclick={() => {
								setup = undefined;
								error = '';
							}}
						>
							Cancel
						</Button>
					</div>
				</Field.Group>
			</form>
		{:else}
			<form class="max-w-sm" onsubmit={enabled ? disable : start}>
				<Field.Group>
					<FormError message={error} />
					<Field.Field>
						<Field.Label for="totp-password">Current password</Field.Label>
						<Input
							id="totp-password"
							type="password"
							autocomplete="current-password"
							required
							bind:value={password}
						/>
					</Field.Field>
					<div>
						<Button type="submit" variant={enabled ? 'destructive' : 'default'} disabled={busy}>
							{#if busy}<Spinner />{/if}
							{enabled ? 'Turn off' : 'Set up'}
						</Button>
					</div>
				</Field.Group>
			</form>
		{/if}
	</Card.Content>
</Card.Root>
