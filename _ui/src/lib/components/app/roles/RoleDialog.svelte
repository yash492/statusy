<script lang="ts">
	import { toast } from 'svelte-sonner';
	import { api, errorMessage, type Permission, type Role } from '#lib/api.js';
	import FormError from '#lib/components/app/shared/FormError.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Checkbox } from '#lib/components/ui/checkbox/index.js';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import * as Field from '#lib/components/ui/field/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import * as Table from '#lib/components/ui/table/index.js';
	import { permissionRows } from '#lib/permissions.js';
	import { can, refreshMe, session } from '#lib/session.svelte.js';

	/** Mounted while open. Creates a role, or edits `role` when given. */
	let { role, onsaved, onclose }: { role?: Role; onsaved: () => void; onclose: () => void } =
		$props();

	// The dialog is remounted for each role, so the initial values are all it needs.
	// svelte-ignore state_referenced_locally
	const initial = role;

	let name = $state(initial?.name ?? '');
	let permissions = $state<Permission[]>([...(initial?.permissions ?? [])]);
	let error = $state('');
	let busy = $state(false);

	const missingSome = $derived(
		permissionRows.some((row) => !can(row.get) || (row.manage && !can(row.manage)))
	);

	function toggle(permission: Permission, on: boolean) {
		permissions = on ? [...permissions, permission] : permissions.filter((p) => p !== permission);
	}

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		error = '';
		busy = true;
		try {
			const body = { name: name.trim(), permissions };
			if (initial) await api.updateRole(initial.id, body);
			else await api.createRole(body);
			toast.success(initial ? 'Role saved.' : 'Role created.');
			if (initial?.id === session.me?.role.id) await refreshMe();
			onsaved();
			onclose();
		} catch (e) {
			error = errorMessage(e);
		} finally {
			busy = false;
		}
	}
</script>

{#snippet box(permission: Permission, label: string)}
	<Table.Cell class="text-center">
		<Checkbox
			aria-label={label}
			disabled={!can(permission)}
			bind:checked={() => permissions.includes(permission), (on) => toggle(permission, on)}
		/>
	</Table.Cell>
{/snippet}

<Dialog.Root open onOpenChange={(open) => !open && onclose()}>
	<Dialog.Content class="max-h-[90dvh] overflow-y-auto">
		<Dialog.Header>
			<Dialog.Title>{initial ? 'Edit role' : 'New role'}</Dialog.Title>
			<Dialog.Description>Manage doesn't include read, so tick both.</Dialog.Description>
		</Dialog.Header>
		<form onsubmit={submit}>
			<Field.Group>
				<FormError message={error} />
				<Field.Field>
					<Field.Label for="role-name">Name</Field.Label>
					<Input id="role-name" autocomplete="off" required bind:value={name} />
				</Field.Field>
				<Field.Field>
					<Table.Root>
						<Table.Header>
							<Table.Row>
								<Table.Head>Permission</Table.Head>
								<Table.Head class="text-center">Read</Table.Head>
								<Table.Head class="text-center">Manage</Table.Head>
							</Table.Row>
						</Table.Header>
						<Table.Body>
							{#each permissionRows as row (row.label)}
								<Table.Row>
									<Table.Cell>{row.label}</Table.Cell>
									{@render box(row.get, `Read ${row.label.toLowerCase()}`)}
									{#if row.manage}
										{@render box(row.manage, `Manage ${row.label.toLowerCase()}`)}
									{:else}
										<Table.Cell class="text-center text-muted-foreground">–</Table.Cell>
									{/if}
								</Table.Row>
							{/each}
						</Table.Body>
					</Table.Root>
					<Field.Description>
						Reading notifications shows their webhook URLs and keys.
						{#if missingSome}You can't grant permissions you don't have.{/if}
					</Field.Description>
				</Field.Field>
				<Dialog.Footer>
					<Button variant="outline" disabled={busy} onclick={onclose}>Cancel</Button>
					<Button type="submit" disabled={busy}>
						{#if busy}<Spinner />{/if}
						{initial ? 'Save' : 'Create role'}
					</Button>
				</Dialog.Footer>
			</Field.Group>
		</form>
	</Dialog.Content>
</Dialog.Root>
