<script lang="ts">
	import { resolve } from '$app/paths';
	import MoreHorizontal from '@lucide/svelte/icons/more-horizontal';
	import { toast } from 'svelte-sonner';
	import { api, errorMessage, type User } from '#lib/api.js';
	import ConfirmDialog from '#lib/components/app/shared/ConfirmDialog.svelte';
	import LoadState from '#lib/components/app/shared/LoadState.svelte';
	import NoAccess from '#lib/components/app/shared/NoAccess.svelte';
	import Page from '#lib/components/app/shared/Page.svelte';
	import TokenDialog from '#lib/components/app/users/TokenDialog.svelte';
	import UserDialog from '#lib/components/app/users/UserDialog.svelte';
	import UserSessionsDialog from '#lib/components/app/users/UserSessionsDialog.svelte';
	import { Badge } from '#lib/components/ui/badge/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import * as Empty from '#lib/components/ui/empty/index.js';
	import * as Table from '#lib/components/ui/table/index.js';
	import { formatDateTime } from '#lib/format.js';
	import { resource } from '#lib/resource.svelte.js';
	import { can, holdsRole, isSuperAdmin, isSuperAdminRole, session } from '#lib/session.svelte.js';

	const users = resource(async () => (await api.users()).users);
	const roles = resource(async () => (await api.roles()).roles);
	const status = resource(() => api.authStatus());
	$effect(() => void status.reload());

	// Derived, so that refreshing the current user only refetches when access changes.
	const canList = $derived(can('users:get'));
	const canListRoles = $derived(can('roles:get'));
	$effect(() => {
		if (canList) void users.reload();
	});
	$effect(() => {
		if (canListRoles) void roles.reload();
	});

	const manage = $derived(can('users:manage'));
	const roleList = $derived(canListRoles ? roles.data : undefined);

	let editing = $state<User | 'new'>();
	let viewingSessions = $state<User>();
	let disabling = $state<User>();
	let deleting = $state<User>();
	let regenerating = $state<User>();
	let resetting = $state<User>();
	let token = $state<{ name: string; value: string }>();

	function isLastSuperAdmin(user: User): boolean {
		const enabled = (users.data ?? []).filter(
			(u) => u.type !== 'api' && isSuperAdminRole(u.role.id) && u.status === 'enabled'
		);
		return enabled.length === 1 && enabled[0].id === user.id;
	}

	/** Saving a user needs every permission of their role. Unknown without the role list. */
	function isUncovered(user: User): boolean {
		const role = roleList?.find((r) => r.id === user.role.id);
		return !!role && !holdsRole(role);
	}

	async function setStatus(user: User, status: User['status']) {
		await api.updateUser(user.id, {
			name: user.name,
			email: user.email,
			role_id: user.role.id,
			status
		});
		toast.success(status === 'enabled' ? 'User enabled.' : 'User disabled.');
		void users.reload();
	}

	async function regenerate(user: User) {
		const { token: value } = await api.regenerateToken(user.id);
		token = { name: user.name, value };
	}

	async function resetSignIn(user: User) {
		await api.resetSignIn(user.id);
		toast.success('Two-factor and passkeys removed.');
		void users.reload();
	}

	async function remove(user: User) {
		await api.deleteUser(user.id);
		toast.success('User deleted.');
		void users.reload();
	}
</script>

{#snippet statusBadge(user: User)}
	<Badge variant={user.status === 'enabled' ? 'outline' : 'destructive'}>
		{user.status === 'enabled' ? 'Enabled' : 'Disabled'}
	</Badge>
{/snippet}

<Page title="Users" description="People who can sign in to Statusy.">
	{#snippet actions()}
		{#if canList && manage}
			<div class="flex flex-col items-end gap-1">
				<Button disabled={!roleList} onclick={() => (editing = 'new')}>New user</Button>
				{#if !canListRoles}
					<p class="text-xs text-muted-foreground">Needs permission to list roles.</p>
				{:else if roles.error}
					<p class="text-xs text-destructive">
						{roles.error}
						<button type="button" class="underline" onclick={roles.reload}>Try again</button>
					</p>
				{/if}
			</div>
		{/if}
	{/snippet}

	{#if !canList}
		<NoAccess what="users" />
	{:else if !users.data || users.error}
		<LoadState error={users.error} onretry={users.reload} />
	{:else if users.data.length === 0}
		<Empty.Root class="border">
			<Empty.Header><Empty.Title>No users</Empty.Title></Empty.Header>
		</Empty.Root>
	{:else}
		<Table.Root>
			<Table.Header class="hidden md:table-header-group">
				<Table.Row>
					<Table.Head>Name</Table.Head>
					<Table.Head class="hidden md:table-cell">Role</Table.Head>
					<Table.Head class="hidden md:table-cell">Status</Table.Head>
					<Table.Head class="hidden md:table-cell">Last sign-in</Table.Head>
					{#if manage}<Table.Head><span class="sr-only">Actions</span></Table.Head>{/if}
				</Table.Row>
			</Table.Header>
			<Table.Body>
				{#each users.data as user (user.id)}
					{@const isSelf = user.id === session.me?.id}
					{@const locked = isSuperAdminRole(user.role.id) && !isSuperAdmin()}
					{@const last = isLastSuperAdmin(user)}
					{@const uncovered = isUncovered(user)}
					<Table.Row>
						<Table.Cell class="wrap-anywhere whitespace-normal">
							<p class="font-medium">
								{user.name}
								{#if isSelf}<Badge variant="secondary" class="ml-2">You</Badge>{/if}
							</p>
							<p class="text-muted-foreground">{user.email ?? 'API user'}</p>
							{#if user.totp_enabled || user.passkey_count}
								<div class="mt-1 flex flex-wrap gap-1">
									{#if user.totp_enabled}<Badge variant="outline">2FA</Badge>{/if}
									{#if user.passkey_count}
										<Badge variant="outline">
											{user.passkey_count} passkey{user.passkey_count === 1 ? '' : 's'}
										</Badge>
									{/if}
								</div>
							{/if}
							<div class="mt-1 flex flex-wrap items-center gap-2 md:hidden">
								<span>{user.role.name}</span>
								{@render statusBadge(user)}
							</div>
							<p class="mt-1 text-xs text-muted-foreground md:hidden">
								Last sign-in: {formatDateTime(user.loggedin_at)}
							</p>
						</Table.Cell>
						<Table.Cell class="hidden md:table-cell">{user.role.name}</Table.Cell>
						<Table.Cell class="hidden md:table-cell">{@render statusBadge(user)}</Table.Cell>
						<Table.Cell class="hidden font-mono md:table-cell">
							{formatDateTime(user.loggedin_at)}
						</Table.Cell>
						{#if manage}
							<Table.Cell class="text-right">
								<DropdownMenu.Root>
									<DropdownMenu.Trigger>
										{#snippet child({ props })}
											<Button
												variant="ghost"
												size="icon-sm"
												aria-label="Actions for {user.name}"
												{...props}
											>
												<MoreHorizontal />
											</Button>
										{/snippet}
									</DropdownMenu.Trigger>
									<DropdownMenu.Content align="end" class="w-52">
										{#if locked}
											<DropdownMenu.Group>
												<DropdownMenu.Label>
													Only a Super Admin can change this account.
												</DropdownMenu.Label>
											</DropdownMenu.Group>
										{:else if uncovered}
											<DropdownMenu.Group>
												<DropdownMenu.Label>
													Their role has permissions you don't have.
												</DropdownMenu.Label>
											</DropdownMenu.Group>
										{/if}
										<DropdownMenu.Item disabled={locked} onSelect={() => (editing = user)}>
											{isSelf || uncovered || user.type === 'api' ? 'Edit' : 'Edit or set password'}
										</DropdownMenu.Item>
										{#if user.type === 'api'}
											<DropdownMenu.Item
												disabled={locked || uncovered}
												onSelect={() => (regenerating = user)}
											>
												Regenerate token
											</DropdownMenu.Item>
										{:else if isSelf}
											<!-- Your own password, sign-in methods and sessions. -->
											<DropdownMenu.Item>
												{#snippet child({ props })}
													<a href={resolve('/profile')} {...props}>Manage on your profile</a>
												{/snippet}
											</DropdownMenu.Item>
										{:else}
											<DropdownMenu.Item onSelect={() => (viewingSessions = user)}>
												Sessions
											</DropdownMenu.Item>
											{#if user.totp_enabled || user.passkey_count}
												<DropdownMenu.Item
													disabled={locked || uncovered}
													onSelect={() => (resetting = user)}
												>
													Reset sign-in methods
												</DropdownMenu.Item>
											{/if}
										{/if}
										{#if user.status === 'enabled'}
											<DropdownMenu.Item
												disabled={locked || uncovered || isSelf || last}
												onSelect={() => (disabling = user)}
											>
												Disable
											</DropdownMenu.Item>
										{:else}
											<DropdownMenu.Item
												disabled={locked || uncovered}
												onSelect={() =>
													setStatus(user, 'enabled').catch((e) => toast.error(errorMessage(e)))}
											>
												Enable
											</DropdownMenu.Item>
										{/if}
										<DropdownMenu.Separator />
										<DropdownMenu.Item
											variant="destructive"
											disabled={locked || uncovered || isSelf || last}
											onSelect={() => (deleting = user)}
										>
											Delete
										</DropdownMenu.Item>
									</DropdownMenu.Content>
								</DropdownMenu.Root>
							</Table.Cell>
						{/if}
					</Table.Row>
				{/each}
			</Table.Body>
		</Table.Root>
	{/if}
</Page>

{#if editing}
	{@const user = editing === 'new' ? undefined : editing}
	<UserDialog
		{user}
		roles={roleList}
		lastSuperAdmin={!!user && isLastSuperAdmin(user)}
		ssoEnabled={status.data?.oidc.enabled}
		passwordsOff={status.data?.password_login_enabled === false}
		ontoken={(name, value) => (token = { name, value })}
		onsaved={users.reload}
		onclose={() => (editing = undefined)}
	/>
{/if}

{#if viewingSessions}
	{@const locked = isSuperAdminRole(viewingSessions.role.id) && !isSuperAdmin()}
	{@const uncovered = isUncovered(viewingSessions)}
	<UserSessionsDialog
		user={viewingSessions}
		canEnd={!locked && !uncovered}
		blockedReason={locked
			? 'Only a Super Admin can end these sessions.'
			: uncovered
				? "Their role has permissions you don't have."
				: undefined}
		onclose={() => (viewingSessions = undefined)}
	/>
{/if}

{#if disabling}
	{@const user = disabling}
	<ConfirmDialog
		title="Disable {user.name}?"
		description="They are signed out and can't sign in until enabled again."
		action="Disable"
		onconfirm={() => setStatus(user, 'disabled')}
		onclose={() => (disabling = undefined)}
	/>
{/if}

{#if deleting}
	{@const user = deleting}
	<ConfirmDialog
		title="Delete {user.name}?"
		description="This removes the account. It can't be undone."
		action="Delete"
		onconfirm={() => remove(user)}
		onclose={() => (deleting = undefined)}
	/>
{/if}

{#if token}
	<TokenDialog name={token.name} token={token.value} onclose={() => (token = undefined)} />
{/if}

{#if regenerating}
	{@const user = regenerating}
	<ConfirmDialog
		title="Regenerate the token for {user.name}?"
		description="The current token stops working at once."
		action="Regenerate"
		onconfirm={() => regenerate(user)}
		onclose={() => (regenerating = undefined)}
	/>
{/if}

{#if resetting}
	{@const user = resetting}
	<ConfirmDialog
		title="Reset sign-in methods for {user.name}?"
		description="Removes their two-factor and passkeys, and signs them out."
		action="Reset"
		onconfirm={() => resetSignIn(user)}
		onclose={() => (resetting = undefined)}
	/>
{/if}
