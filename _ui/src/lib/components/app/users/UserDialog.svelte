<script lang="ts">
	import { resolve } from '$app/paths';
	import { toast } from 'svelte-sonner';
	import { api, errorMessage, type Role, type User, type UserStatus } from '#lib/api.js';
	import FormError from '#lib/components/app/shared/FormError.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import * as Field from '#lib/components/ui/field/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import * as Select from '#lib/components/ui/select/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { passwordProblem } from '#lib/format.js';
	import { holdsRole, refreshMe, session } from '#lib/session.svelte.js';

	/** Mounted while open. Creates a user, or edits `user` when given. */
	let {
		user,
		roles,
		lastSuperAdmin = false,
		ssoEnabled = false,
		passwordsOff = false,
		onsaved,
		onclose
	}: {
		user?: User;
		/** Undefined when the signed-in user may not list roles. */
		roles?: Role[];
		lastSuperAdmin?: boolean;
		/** With SSO on, a new user needs no password. */
		ssoEnabled?: boolean;
		/** With password sign-in off, the server refuses passwords. */
		passwordsOff?: boolean;
		onsaved: () => void;
		onclose: () => void;
	} = $props();

	// The dialog is remounted for each user, so the initial values are all it needs.
	// svelte-ignore state_referenced_locally
	const initial = user;
	const isSelf = initial?.id === session.me?.id;

	let name = $state(initial?.name ?? '');
	let email = $state(initial?.email ?? '');
	let roleId = $state(initial ? String(initial.role.id) : '');
	let status = $state<UserStatus>(initial?.status ?? 'enabled');
	let password = $state('');
	let passwordError = $state('');
	let roleError = $state('');
	let error = $state('');
	let busy = $state(false);

	const roleItems = $derived(
		roles
			? roles.map((r) => ({ value: String(r.id), label: r.name, disabled: !holdsRole(r) }))
			: initial
				? [{ value: String(initial.role.id), label: initial.role.name, disabled: false }]
				: []
	);
	const statusItems: { value: UserStatus; label: string }[] = [
		{ value: 'enabled', label: 'Enabled' },
		{ value: 'disabled', label: 'Disabled' }
	];

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		error = '';
		const role = roles?.find((r) => String(r.id) === roleId);
		roleError = !roleId
			? 'Choose a role.'
			: role && !holdsRole(role)
				? 'Choose a role you can assign.'
				: '';
		const optional = passwordsOff || initial || ssoEnabled;
		passwordError = optional && !password ? '' : passwordProblem(password);
		if (roleError || passwordError) return;

		const body = {
			name: name.trim(),
			email: email.trim(),
			role_id: Number(roleId),
			status,
			password: passwordsOff ? undefined : password || undefined
		};
		busy = true;
		try {
			if (initial) await api.updateUser(initial.id, body);
			else await api.createUser(body);
			toast.success(initial ? 'User saved.' : 'User created.');
			if (isSelf) await refreshMe();
			onsaved();
			onclose();
		} catch (e) {
			error = errorMessage(e);
		} finally {
			busy = false;
		}
	}
</script>

<Dialog.Root open onOpenChange={(open) => !open && onclose()}>
	<Dialog.Content class="max-h-[90dvh] overflow-y-auto">
		<Dialog.Header>
			<Dialog.Title>{initial ? 'Edit user' : 'New user'}</Dialog.Title>
			<Dialog.Description>
				{#if initial}
					{initial.email}
				{:else if passwordsOff}
					They sign in through SSO.
				{:else}
					Pass the password on to them yourself.
				{/if}
			</Dialog.Description>
		</Dialog.Header>
		<form onsubmit={submit}>
			<Field.Group>
				<FormError message={error} />
				<Field.Field>
					<Field.Label for="user-name">Name</Field.Label>
					<Input id="user-name" autocomplete="off" required bind:value={name} />
				</Field.Field>
				<Field.Field>
					<Field.Label for="user-email">Email</Field.Label>
					<Input id="user-email" type="email" autocomplete="off" required bind:value={email} />
				</Field.Field>
				<Field.Field data-invalid={!!roleError}>
					<Field.Label for="user-role">Role</Field.Label>
					<Select.Root
						type="single"
						items={roleItems}
						disabled={!roles || lastSuperAdmin}
						bind:value={roleId}
					>
						<Select.Trigger id="user-role" class="w-full" aria-invalid={!!roleError}>
							<Select.Value placeholder="Choose a role" />
						</Select.Trigger>
						<Select.Content>
							{#each roleItems as item (item.value)}
								<Select.Item {...item} />
							{/each}
						</Select.Content>
					</Select.Root>
					{#if lastSuperAdmin}
						<Field.Description>The last Super Admin can't be changed.</Field.Description>
					{:else if !roles}
						<Field.Description>Your role doesn't allow you to list roles.</Field.Description>
					{:else if roleItems.some((item) => item.disabled)}
						<Field.Description>
							You can't assign a role with permissions you don't have.
						</Field.Description>
					{/if}
					<Field.Error>{roleError}</Field.Error>
				</Field.Field>
				<Field.Field>
					<Field.Label for="user-status">Status</Field.Label>
					<Select.Root
						type="single"
						items={statusItems}
						disabled={isSelf || lastSuperAdmin}
						bind:value={() => status, (value) => (status = value as UserStatus)}
					>
						<Select.Trigger id="user-status" class="w-full">
							<Select.Value />
						</Select.Trigger>
						<Select.Content>
							{#each statusItems as item (item.value)}
								<Select.Item {...item} />
							{/each}
						</Select.Content>
					</Select.Root>
					{#if isSelf}
						<Field.Description>You can't disable yourself.</Field.Description>
					{/if}
				</Field.Field>
				<!-- Your own password is changed on the profile page, which keeps you signed in. -->
				{#if isSelf}
					<p class="text-sm text-muted-foreground">
						Change your password and sign-in methods on
						<a class="underline" href={resolve('/profile')} onclick={onclose}>your profile</a>.
					</p>
				{:else if !passwordsOff}
					<Field.Field data-invalid={!!passwordError}>
						<Field.Label for="user-password">
							{initial ? 'New password' : 'Password'}
						</Field.Label>
						<Input
							id="user-password"
							type="password"
							autocomplete="new-password"
							required={!initial && !ssoEnabled}
							aria-invalid={!!passwordError}
							bind:value={password}
						/>
						<Field.Description>
							{initial
								? 'Leave blank to keep the current one. A new one signs them out.'
								: ssoEnabled
									? 'Optional with SSO: leave blank to sign in only through the provider.'
									: '8 to 72 characters.'}
						</Field.Description>
						<Field.Error>{passwordError}</Field.Error>
					</Field.Field>
				{/if}
				<Dialog.Footer>
					<Button variant="outline" disabled={busy} onclick={onclose}>Cancel</Button>
					<Button type="submit" disabled={busy}>
						{#if busy}<Spinner />{/if}
						{initial ? 'Save' : 'Create user'}
					</Button>
				</Dialog.Footer>
			</Field.Group>
		</form>
	</Dialog.Content>
</Dialog.Root>
