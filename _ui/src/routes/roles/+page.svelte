<script lang="ts">
	import { toast } from 'svelte-sonner';
	import { api, type Role } from '#lib/api.js';
	import RoleDialog from '#lib/components/app/roles/RoleDialog.svelte';
	import ConfirmDialog from '#lib/components/app/shared/ConfirmDialog.svelte';
	import LoadState from '#lib/components/app/shared/LoadState.svelte';
	import NoAccess from '#lib/components/app/shared/NoAccess.svelte';
	import Page from '#lib/components/app/shared/Page.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as Empty from '#lib/components/ui/empty/index.js';
	import * as Table from '#lib/components/ui/table/index.js';
	import { permissionRows } from '#lib/permissions.js';
	import { resource } from '#lib/resource.svelte.js';
	import { can, holdsRole } from '#lib/session.svelte.js';

	const roles = resource(async () => (await api.roles()).roles);

	// Derived, so that refreshing the current user only refetches when access changes.
	const canList = $derived(can('roles:get'));
	$effect(() => {
		if (canList) void roles.reload();
	});

	const manage = $derived(can('roles:manage'));

	let editing = $state<Role | 'new'>();
	let deleting = $state<Role>();

	function summary(role: Role): string {
		if (role.is_super_admin) return 'Everything';
		const parts = permissionRows.flatMap((row) => {
			const access = [
				role.permissions.includes(row.get) && 'read',
				row.manage && role.permissions.includes(row.manage) && 'manage'
			].filter(Boolean);
			return access.length ? [`${row.label}: ${access.join(', ')}`] : [];
		});
		return parts.join(' · ') || 'No permissions';
	}

	/** Why the role can't be changed, or an empty string. */
	function editBlocked(role: Role): string {
		if (role.is_super_admin) return "Super Admin can't be changed.";
		if (!holdsRole(role)) return "It has permissions you don't have.";
		return '';
	}

	async function remove(role: Role) {
		await api.deleteRole(role.id);
		toast.success('Role deleted.');
		void roles.reload();
	}
</script>

<Page title="Roles" description="What each user is allowed to do.">
	{#snippet actions()}
		{#if canList && manage}
			<Button onclick={() => (editing = 'new')}>New role</Button>
		{/if}
	{/snippet}

	{#if !canList}
		<NoAccess what="roles" />
	{:else if !roles.data || roles.error}
		<LoadState error={roles.error} onretry={roles.reload} />
	{:else if roles.data.length === 0}
		<Empty.Root class="border">
			<Empty.Header><Empty.Title>No roles</Empty.Title></Empty.Header>
		</Empty.Root>
	{:else}
		<Table.Root>
			<Table.Header class="hidden md:table-header-group">
				<Table.Row>
					<Table.Head>Name</Table.Head>
					<Table.Head class="hidden md:table-cell">Permissions</Table.Head>
					<Table.Head class="hidden md:table-cell">Users</Table.Head>
					{#if manage}<Table.Head><span class="sr-only">Actions</span></Table.Head>{/if}
				</Table.Row>
			</Table.Header>
			<Table.Body>
				{#each roles.data as role (role.id)}
					{@const blocked = editBlocked(role)}
					{@const deleteBlocked = role.is_super_admin
						? blocked
						: role.user_count > 0
							? "A role in use can't be deleted."
							: ''}
					<Table.Row>
						<Table.Cell class="wrap-anywhere whitespace-normal">
							<p class="font-medium">{role.name}</p>
							<p class="mt-1 text-muted-foreground md:hidden">{summary(role)}</p>
							<p class="mt-1 text-xs text-muted-foreground md:hidden">
								{role.user_count}
								{role.user_count === 1 ? 'user' : 'users'}
							</p>
						</Table.Cell>
						<Table.Cell class="hidden whitespace-normal text-muted-foreground md:table-cell">
							{summary(role)}
						</Table.Cell>
						<Table.Cell class="hidden font-mono md:table-cell">{role.user_count}</Table.Cell>
						{#if manage}
							<Table.Cell class="text-right">
								<div class="flex justify-end gap-2">
									<Button
										variant="outline"
										size="sm"
										disabled={!!blocked}
										onclick={() => (editing = role)}>Edit</Button
									>
									<Button
										variant="destructive"
										size="sm"
										disabled={!!deleteBlocked}
										onclick={() => (deleting = role)}>Delete</Button
									>
								</div>
								{#if blocked || deleteBlocked}
									<p
										class="mt-1 ml-auto max-w-36 text-xs whitespace-normal text-muted-foreground md:max-w-none"
									>
										{blocked || deleteBlocked}
									</p>
								{/if}
							</Table.Cell>
						{/if}
					</Table.Row>
				{/each}
			</Table.Body>
		</Table.Root>
	{/if}
</Page>

{#if editing}
	<RoleDialog
		role={editing === 'new' ? undefined : editing}
		onsaved={roles.reload}
		onclose={() => (editing = undefined)}
	/>
{/if}

{#if deleting}
	{@const role = deleting}
	<ConfirmDialog
		title="Delete {role.name}?"
		description="This can't be undone."
		action="Delete"
		onconfirm={() => remove(role)}
		onclose={() => (deleting = undefined)}
	/>
{/if}
