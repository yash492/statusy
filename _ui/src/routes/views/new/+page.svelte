<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { toast } from 'svelte-sonner';
	import { api, errorMessage } from '#lib/api.js';
	import FormError from '#lib/components/app/shared/FormError.svelte';
	import NoAccess from '#lib/components/app/shared/NoAccess.svelte';
	import Page from '#lib/components/app/shared/Page.svelte';
	import ViewFields from '#lib/components/app/views/ViewFields.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as Field from '#lib/components/ui/field/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { can } from '#lib/session.svelte.js';
	import { views } from '#lib/views.svelte.js';

	let name = $state('');
	let description = $state('');
	let error = $state('');
	let busy = $state(false);

	async function create(event: SubmitEvent) {
		event.preventDefault();
		busy = true;
		error = '';
		try {
			const view = await api.createView({ name: name.trim(), description: description.trim() });
			await views.reload();
			toast.success(`View “${view.name}” created.`);
			await goto(resolve('/views/[viewId]', { viewId: view.public_id }));
		} catch (e) {
			error = errorMessage(e);
		} finally {
			busy = false;
		}
	}
</script>

<Page title="New view" description="A view has its own services, notifications and settings.">
	{#if !can('views:manage')}
		<NoAccess what="this form" />
	{:else}
		<form class="max-w-xl" onsubmit={create}>
			<Field.Group>
				<FormError message={error} />
				<ViewFields bind:name bind:description />
				<div class="flex justify-end gap-2">
					<Button variant="outline" href={resolve('/')}>Cancel</Button>
					<Button type="submit" disabled={busy || !name.trim()}>
						{#if busy}<Spinner />{/if}
						Create view
					</Button>
				</div>
			</Field.Group>
		</form>
	{/if}
</Page>
