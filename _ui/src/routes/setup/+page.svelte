<script lang="ts">
	import { goto, refreshAll } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { api, ApiError, errorMessage } from '#lib/api.js';
	import AuthCard from '#lib/components/app/auth/AuthCard.svelte';
	import FormError from '#lib/components/app/shared/FormError.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as Field from '#lib/components/ui/field/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { passwordProblem } from '#lib/format.js';
	import { session } from '#lib/session.svelte.js';

	let name = $state('');
	let email = $state('');
	let password = $state('');
	let passwordError = $state('');
	let busy = $state(false);
	let error = $state('');

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		error = '';
		passwordError = passwordProblem(password);
		if (passwordError) return;

		busy = true;
		try {
			session.me = await api.setup({ name: name.trim(), email: email.trim(), password });
			await goto(resolve('/'), { replace: true });
		} catch (e) {
			// Someone else finished setup first; the guard moves us to the login page.
			if (e instanceof ApiError && e.status === 409) await refreshAll();
			else error = errorMessage(e);
		} finally {
			busy = false;
		}
	}
</script>

<svelte:head><title>Set up · Statusy</title></svelte:head>

<AuthCard title="Set up Statusy" description="Create the first account. It is a Super Admin.">
	<form onsubmit={submit}>
		<Field.Group>
			<FormError message={error} />
			<Field.Field>
				<Field.Label for="name">Name</Field.Label>
				<Input id="name" autocomplete="name" required bind:value={name} />
			</Field.Field>
			<Field.Field>
				<Field.Label for="email">Email</Field.Label>
				<Input id="email" type="email" autocomplete="username" required bind:value={email} />
			</Field.Field>
			<Field.Field data-invalid={!!passwordError}>
				<Field.Label for="password">Password</Field.Label>
				<Input
					id="password"
					type="password"
					autocomplete="new-password"
					required
					aria-invalid={!!passwordError}
					bind:value={password}
				/>
				<Field.Description>8 to 72 characters.</Field.Description>
				<Field.Error>{passwordError}</Field.Error>
			</Field.Field>
			<Button type="submit" disabled={busy}>
				{#if busy}<Spinner />{/if}
				Create account
			</Button>
		</Field.Group>
	</form>
</AuthCard>
