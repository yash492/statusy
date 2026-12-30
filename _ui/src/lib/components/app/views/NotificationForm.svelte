<script lang="ts">
	import { errorMessage, type NotificationInput } from '#lib/api.js';
	import FormError from '#lib/components/app/shared/FormError.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as Field from '#lib/components/ui/field/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import * as Select from '#lib/components/ui/select/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { notificationTypes } from '#lib/notification-types.js';

	let {
		initial,
		submit,
		cancelHref,
		onsubmit
	}: {
		initial?: NotificationInput;
		submit: string;
		cancelHref: string;
		onsubmit: (input: NotificationInput) => Promise<void>;
	} = $props();

	// svelte-ignore state_referenced_locally
	const start = initial;
	let name = $state(start?.name ?? '');
	let type = $state<string>(start?.type ?? 'slack');
	const channel = $derived(notificationTypes.find((t) => t.value === type)!);
	const stored = notificationTypes.find((t) => t.value === start?.type);
	let target = $state(stored ? String(start?.config[stored.key] ?? '') : '');
	let headers = $state(
		Object.entries((start?.config.headers as Record<string, string>) ?? {}).map(([key, value]) => ({
			key,
			value
		}))
	);
	let error = $state('');
	let busy = $state(false);

	async function save(event: SubmitEvent) {
		event.preventDefault();
		error = '';
		busy = true;
		try {
			const config: Record<string, unknown> = { [channel.key]: target.trim() };
			if (channel.value === 'webhook') {
				config.headers = Object.fromEntries(
					headers.filter((h) => h.key.trim()).map((h) => [h.key.trim(), h.value])
				);
			}
			await onsubmit({ name: name.trim(), type: channel.value, config });
		} catch (e) {
			error = errorMessage(e);
		} finally {
			busy = false;
		}
	}
</script>

<form class="max-w-xl" onsubmit={save}>
	<Field.Group>
		<FormError message={error} />
		<Field.Field>
			<Field.Label for="notification-name">Name</Field.Label>
			<Input id="notification-name" required autocomplete="off" bind:value={name} />
		</Field.Field>
		<Field.Field>
			<Field.Label for="notification-type">Type</Field.Label>
			<Select.Root type="single" items={notificationTypes} bind:value={type}>
				<Select.Trigger id="notification-type" class="w-full">
					<Select.Value />
				</Select.Trigger>
				<Select.Content>
					{#each notificationTypes as item (item.value)}
						<Select.Item value={item.value} label={item.label} />
					{/each}
				</Select.Content>
			</Select.Root>
		</Field.Field>
		<Field.Field>
			<Field.Label for="notification-target">{channel.field}</Field.Label>
			<Input
				id="notification-target"
				type={channel.key === 'routing_key' ? 'text' : 'url'}
				required
				autocomplete="off"
				bind:value={target}
			/>
		</Field.Field>
		{#if channel.value === 'webhook'}
			<Field.Field>
				<Field.Label>Headers (optional)</Field.Label>
				{#each headers as header, i (i)}
					<div class="flex gap-2">
						<Input aria-label="Header name" placeholder="Header-Name" bind:value={header.key} />
						<Input aria-label="Header value" placeholder="Value" bind:value={header.value} />
						<Button variant="outline" onclick={() => headers.splice(i, 1)}>Remove</Button>
					</div>
				{/each}
				<div>
					<Button variant="ghost" size="sm" onclick={() => headers.push({ key: '', value: '' })}>
						Add header
					</Button>
				</div>
			</Field.Field>
		{/if}
		<div class="flex justify-end gap-2">
			<Button variant="outline" href={cancelHref}>Cancel</Button>
			<Button type="submit" disabled={busy}>
				{#if busy}<Spinner />{/if}
				{submit}
			</Button>
		</div>
	</Field.Group>
</form>
