<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import KeyRound from '@lucide/svelte/icons/key-round';
	import { api, ApiError, errorMessage, type Me } from '#lib/api.js';
	import AuthCard from '#lib/components/app/auth/AuthCard.svelte';
	import FormError from '#lib/components/app/shared/FormError.svelte';
	import LoadState from '#lib/components/app/shared/LoadState.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as Field from '#lib/components/ui/field/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { getPasskey, passkeysSupported } from '#lib/passkeys.js';
	import { safeNext } from '#lib/redirect.js';
	import { resource } from '#lib/resource.svelte.js';
	import { session } from '#lib/session.svelte.js';

	const status = resource(() => api.authStatus());
	onMount(() => void status.reload());

	let email = $state('');
	let password = $state('');
	let code = $state('');
	let step = $state<'password' | 'code'>('password');
	let busy = $state(false);
	let error = $state(
		page.url.searchParams.get('error') === 'sso'
			? 'Single sign-on failed. Try again, or ask an admin to check your account.'
			: ''
	);

	const next = $derived(safeNext(page.url.searchParams.get('next')));
	const passkeys = $derived(!!status.data?.passkeys_enabled && passkeysSupported());
	const sso = $derived(status.data?.oidc.enabled ? status.data.oidc : undefined);
	const withPassword = $derived(status.data?.password_login_enabled);

	async function signedIn(me: Me) {
		session.me = me;
		// goto rejects when the path matches no route.
		// eslint-disable-next-line svelte/no-navigation-without-resolve -- safeNext() returns a resolved path
		await goto(next, { replace: true }).catch(() => goto(resolve('/'), { replace: true }));
	}

	async function attempt(work: () => Promise<void>) {
		busy = true;
		error = '';
		try {
			await work();
		} catch (e) {
			error = errorMessage(e);
		} finally {
			busy = false;
		}
	}

	function submitPassword(event: SubmitEvent) {
		event.preventDefault();
		void attempt(async () => {
			try {
				const result = await api.login({ email: email.trim(), password });
				if ('two_factor_required' in result) {
					password = code = '';
					step = 'code';
				} else {
					await signedIn(result);
				}
			} catch (e) {
				if (!(e instanceof ApiError && e.status === 429)) password = '';
				throw e;
			}
		});
	}

	function submitCode(event: SubmitEvent) {
		event.preventDefault();
		void attempt(async () => {
			try {
				await signedIn(await api.loginCode(code.replace(/\s/g, '')));
			} catch (e) {
				code = '';
				if (e instanceof ApiError && e.message === 'sign-in expired, start again') {
					step = 'password';
				}
				throw e;
			}
		});
	}

	function usePasskey() {
		void attempt(async () => {
			const { publicKey } = await api.beginPasskeyLogin();
			await signedIn(await api.finishPasskeyLogin(await getPasskey(publicKey)));
		});
	}
</script>

<svelte:head><title>Sign in · Statusy</title></svelte:head>

<AuthCard
	title={step === 'code' ? 'Enter your code' : 'Sign in'}
	description={step === 'code'
		? 'Open your authenticator app and type the 6-digit code for Statusy.'
		: withPassword === false
			? 'Password sign-in is turned off.'
			: 'Use your Statusy account.'}
>
	{#if !status.data}
		<LoadState error={status.error} onretry={status.reload} />
	{:else if step === 'code'}
		<form onsubmit={submitCode}>
			<Field.Group>
				<FormError message={error} />
				<Field.Field>
					<Field.Label for="code">Code</Field.Label>
					<Input
						id="code"
						inputmode="numeric"
						autocomplete="one-time-code"
						required
						autofocus
						bind:value={code}
					/>
					<Field.Description>Lost your device? Ask an admin to reset it.</Field.Description>
				</Field.Field>
				<Button type="submit" disabled={busy}>
					{#if busy}<Spinner />{/if}
					Verify
				</Button>
				<Button
					variant="ghost"
					onclick={() => {
						step = 'password';
						error = '';
					}}
				>
					Back to sign in
				</Button>
			</Field.Group>
		</form>
	{:else}
		<Field.Group>
			<FormError message={error} />
			{#if withPassword}
				<form onsubmit={submitPassword}>
					<Field.Group>
						<Field.Field>
							<Field.Label for="email">Email</Field.Label>
							<Input id="email" type="email" autocomplete="username" required bind:value={email} />
						</Field.Field>
						<Field.Field>
							<Field.Label for="password">Password</Field.Label>
							<Input
								id="password"
								type="password"
								autocomplete="current-password"
								required
								bind:value={password}
							/>
							<Field.Description>Forgot it? Ask an admin to set a new one.</Field.Description>
						</Field.Field>
						<Button type="submit" disabled={busy}>
							{#if busy}<Spinner />{/if}
							Sign in
						</Button>
					</Field.Group>
				</form>
			{/if}
			{#if sso || passkeys}
				{#if withPassword}<Field.Separator>or</Field.Separator>{/if}
				<div class="flex flex-col gap-2">
					{#if sso}
						<!-- A full page load: the server redirects to the provider. -->
						<Button
							variant={withPassword ? 'outline' : 'default'}
							href="/api/auth/oidc/login?{new URLSearchParams({ next })}"
							data-sveltekit-reload
						>
							Sign in with {sso.provider_name || 'SSO'}
						</Button>
					{/if}
					{#if passkeys}
						<Button variant="outline" disabled={busy} onclick={usePasskey}>
							<KeyRound /> Sign in with a passkey
						</Button>
					{/if}
				</div>
			{/if}
		</Field.Group>
	{/if}
</AuthCard>
