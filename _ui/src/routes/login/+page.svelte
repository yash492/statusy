<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { api, ApiError, errorMessage, type Me } from '#lib/api.js';
	import AuthCard from '#lib/components/app/auth/AuthCard.svelte';
	import FormError from '#lib/components/app/shared/FormError.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as Field from '#lib/components/ui/field/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { safeNext } from '#lib/redirect.js';
	import { session } from '#lib/session.svelte.js';

	let email = $state('');
	let password = $state('');
	let busy = $state(false);
	let error = $state('');

	const next = $derived(safeNext(page.url.searchParams.get('next')));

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
				await signedIn(await api.login({ email: email.trim(), password }));
			} catch (e) {
				if (!(e instanceof ApiError && e.status === 429)) password = '';
				throw e;
			}
		});
	}
</script>

<svelte:head><title>Sign in · Statusy</title></svelte:head>

<AuthCard title="Sign in" description="Use your Statusy email and password.">
	<form onsubmit={submitPassword}>
		<Field.Group>
			<FormError message={error} />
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
</AuthCard>
