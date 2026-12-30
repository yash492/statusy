<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { toast } from 'svelte-sonner';
	import { api, errorMessage } from '#lib/api.js';
	import ConfirmDialog from '#lib/components/app/shared/ConfirmDialog.svelte';
	import FormError from '#lib/components/app/shared/FormError.svelte';
	import NoAccess from '#lib/components/app/shared/NoAccess.svelte';
	import ViewFields from '#lib/components/app/views/ViewFields.svelte';
	import ViewHeader from '#lib/components/app/views/ViewHeader.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Checkbox } from '#lib/components/ui/checkbox/index.js';
	import * as Field from '#lib/components/ui/field/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { can } from '#lib/session.svelte.js';
	import { views } from '#lib/views.svelte.js';

	const viewId = page.params.viewId!;
	const view = $derived(views.data!.find((v) => v.public_id === viewId)!);

	// The page is remounted per view, so the initial values are all it needs.
	const initial = views.data!.find((v) => v.public_id === viewId)!;
	let name = $state(initial.name);
	let description = $state(initial.description);
	let isDefault = $state(initial.is_default);
	let error = $state('');
	let busy = $state(false);
	let deleting = $state(false);

	async function save(event: SubmitEvent) {
		event.preventDefault();
		busy = true;
		error = '';
		try {
			await api.updateView(viewId, {
				name: name.trim(),
				description: description.trim(),
				is_default: isDefault
			});
			await views.reload();
			toast.success('View saved.');
		} catch (e) {
			error = errorMessage(e);
		} finally {
			busy = false;
		}
	}

	async function remove() {
		const { name } = view;
		await api.deleteView(viewId);
		toast.success(`View “${name}” deleted.`);
		await goto(resolve('/'));
		void views.reload();
	}
</script>

<ViewHeader {view} />

{#if !can('views:manage')}
	<NoAccess what="view settings" />
{:else}
	<form class="max-w-xl" onsubmit={save}>
		<Field.Group>
			<FormError message={error} />
			<ViewFields bind:name bind:description />
			<label class="flex items-center gap-2 text-sm">
				<Checkbox bind:checked={isDefault} disabled={initial.is_default} />
				Default view, opened first
			</label>
			<div>
				<Button type="submit" disabled={busy || !name.trim()}>
					{#if busy}<Spinner />{/if}
					Save changes
				</Button>
			</div>
		</Field.Group>
	</form>

	<section class="flex max-w-xl flex-col items-start gap-2 border-t pt-4">
		<h2 class="font-semibold">Delete view</h2>
		<p class="text-sm text-muted-foreground">
			Removes this view with its services and notifications.
			{#if view.is_default}
				The default view can't be deleted. Make another view the default first.
			{/if}
		</p>
		<Button variant="destructive" disabled={view.is_default} onclick={() => (deleting = true)}>
			Delete view
		</Button>
	</section>
{/if}

{#if deleting}
	<ConfirmDialog
		title="Delete {view.name}?"
		description="This can't be undone."
		action="Delete"
		onconfirm={remove}
		onclose={() => (deleting = false)}
	/>
{/if}
