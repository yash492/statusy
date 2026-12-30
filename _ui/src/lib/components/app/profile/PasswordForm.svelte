<script lang="ts">
	import { toast } from 'svelte-sonner';
	import { api, ApiError, errorMessage } from '#lib/api.js';
	import FormError from '#lib/components/app/shared/FormError.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as Field from '#lib/components/ui/field/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { passwordProblem } from '#lib/format.js';
	import { refreshMe } from '#lib/session.svelte.js';

	let { onchanged }: { onchanged: () => void } = $props();

	let current = $state('');
	let next = $state('');
	let repeat = $state('');
	let nextError = $state('');
	let repeatError = $state('');
	let error = $state('');
	let busy = $state(false);

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		error = '';
		nextError = passwordProblem(next);
		repeatError = next === repeat ? '' : "The passwords don't match.";
		if (nextError || repeatError) return;

		busy = true;
		try {
			await api.changePassword({ current_password: current, new_password: next });
			current = next = repeat = '';
			toast.success('Password changed. Your other sessions were signed out.');
			onchanged();
		} catch (e) {
			// Sends us to the login page if it was the session that was rejected.
			if (e instanceof ApiError && e.status === 401) await refreshMe();
			error = errorMessage(e);
		} finally {
			busy = false;
		}
	}
</script>

<form onsubmit={submit}>
	<Field.Group>
		<FormError message={error} />
		<Field.Field>
			<Field.Label for="current-password">Current password</Field.Label>
			<Input
				id="current-password"
				type="password"
				autocomplete="current-password"
				required
				bind:value={current}
			/>
		</Field.Field>
		<Field.Field data-invalid={!!nextError}>
			<Field.Label for="new-password">New password</Field.Label>
			<Input
				id="new-password"
				type="password"
				autocomplete="new-password"
				required
				aria-invalid={!!nextError}
				bind:value={next}
			/>
			<Field.Description>8 to 72 characters.</Field.Description>
			<Field.Error>{nextError}</Field.Error>
		</Field.Field>
		<Field.Field data-invalid={!!repeatError}>
			<Field.Label for="repeat-password">Repeat new password</Field.Label>
			<Input
				id="repeat-password"
				type="password"
				autocomplete="new-password"
				required
				aria-invalid={!!repeatError}
				bind:value={repeat}
			/>
			<Field.Error>{repeatError}</Field.Error>
		</Field.Field>
		<div>
			<Button type="submit" disabled={busy}>
				{#if busy}<Spinner />{/if}
				Change password
			</Button>
		</div>
	</Field.Group>
</form>
