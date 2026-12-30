<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { toast } from 'svelte-sonner';
	import { api, type NotificationInput } from '#lib/api.js';
	import ConfirmDialog from '#lib/components/app/shared/ConfirmDialog.svelte';
	import LoadState from '#lib/components/app/shared/LoadState.svelte';
	import NoAccess from '#lib/components/app/shared/NoAccess.svelte';
	import Crumbs from '#lib/components/app/views/Crumbs.svelte';
	import NotificationForm from '#lib/components/app/views/NotificationForm.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { resource } from '#lib/resource.svelte.js';
	import { can } from '#lib/session.svelte.js';
	import { views } from '#lib/views.svelte.js';

	const viewId = page.params.viewId!;
	const id = page.params.notificationId!;
	const isNew = id === 'new';
	const view = $derived(views.data!.find((v) => v.public_id === viewId)!);
	const listHref = resolve('/views/[viewId]/notifications', { viewId });

	const existing = resource(async () => {
		const all = (await api.notifications(viewId)).notifications;
		const found = all.find((n) => String(n.id) === id);
		if (!found) throw new Error('This notification no longer exists.');
		return found;
	});
	onMount(() => {
		if (!isNew && can('notifications:manage')) void existing.reload();
	});

	let deleting = $state(false);

	async function save(input: NotificationInput) {
		if (isNew) await api.addNotification(viewId, input);
		else await api.updateNotification(viewId, Number(id), input);
		toast.success(isNew ? 'Notification added.' : 'Notification saved.');
		await goto(listHref);
	}

	async function remove() {
		await api.deleteNotification(viewId, Number(id));
		toast.success('Notification deleted.');
		await goto(listHref);
	}

	const title = isNew ? 'Add notification' : 'Edit notification';
</script>

<svelte:head><title>{title} · Statusy</title></svelte:head>

<Crumbs
	items={[
		{ label: view.name, href: resolve('/views/[viewId]', { viewId }) },
		{ label: 'Notifications', href: listHref },
		{ label: title }
	]}
/>
<h1 class="text-xl font-semibold">{title}</h1>

{#if !can('notifications:manage')}
	<NoAccess what="this form" />
{:else if isNew}
	<NotificationForm submit="Add notification" cancelHref={listHref} onsubmit={save} />
{:else if !existing.data}
	<LoadState error={existing.error} onretry={existing.reload} />
{:else}
	<NotificationForm
		initial={existing.data}
		submit="Save changes"
		cancelHref={listHref}
		onsubmit={save}
	/>
	<div class="max-w-xl border-t pt-4">
		<Button variant="destructive" onclick={() => (deleting = true)}>Delete notification</Button>
	</div>
{/if}

{#if deleting}
	<ConfirmDialog
		title="Delete this notification?"
		description="Alerts stop being sent to it."
		action="Delete"
		onconfirm={remove}
		onclose={() => (deleting = false)}
	/>
{/if}
