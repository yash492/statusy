<script lang="ts">
	import type { ServiceComponents, ViewServiceConfig } from '#lib/api.js';
	import { errorMessage } from '#lib/api.js';
	import FormError from '#lib/components/app/shared/FormError.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Checkbox } from '#lib/components/ui/checkbox/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';

	/** What to alert on and which components to watch. Mounted once per service. */
	let {
		components,
		initial,
		submit,
		cancelHref,
		onsubmit
	}: {
		components: ServiceComponents;
		initial?: ViewServiceConfig;
		submit: string;
		cancelHref: string;
		onsubmit: (config: ViewServiceConfig) => Promise<void>;
	} = $props();

	// svelte-ignore state_referenced_locally
	const start = initial;
	let incidents = $state(start?.monitor_incidents ?? true);
	let maintenances = $state(start?.monitor_scheduled_maintenances ?? true);
	let all = $state(start?.include_all_components ?? true);
	let groupIds = $state<number[]>(start?.component_group_ids ?? []);
	let componentIds = $state<number[]>(start?.component_ids ?? []);
	let filter = $state('');
	let error = $state('');
	let busy = $state(false);

	const query = $derived(filter.trim().toLowerCase());
	const matches = (name: string) => name.toLowerCase().includes(query);
	/** Provider IDs hold short names people search for, like `ec2-us-east-1`. */
	const matchesComponent = (c: { name: string; provider_id: string }) =>
		matches(c.name) || c.provider_id.toLowerCase().startsWith(query);
	const groups = $derived(
		components.grouped_components.filter(
			(g) => matches(g.name) || g.components.some(matchesComponent)
		)
	);
	const ungrouped = $derived(components.ungrouped_components.filter(matchesComponent));
	const hasComponents = $derived(
		components.grouped_components.length + components.ungrouped_components.length > 0
	);

	const toggle = (list: number[], id: number, on: boolean) =>
		on ? [...list, id] : list.filter((item) => item !== id);

	/** A checked group covers its components, including ones added later. */
	function toggleGroup(group: ServiceComponents['grouped_components'][number], on: boolean) {
		groupIds = toggle(groupIds, group.id, on);
		const inside = new Set(group.components.map((c) => c.id));
		componentIds = componentIds.filter((id) => !inside.has(id));
	}

	async function save(event: SubmitEvent) {
		event.preventDefault();
		error = '';
		if (!incidents && !maintenances) {
			error = 'Alert on incidents, scheduled maintenance, or both.';
			return;
		}
		if (!all && !groupIds.length && !componentIds.length) {
			error = 'Choose at least one component, or watch all of them.';
			return;
		}
		busy = true;
		try {
			await onsubmit({
				monitor_incidents: incidents,
				monitor_scheduled_maintenances: maintenances,
				include_all_components: all,
				component_ids: all ? [] : componentIds,
				component_group_ids: all ? [] : groupIds
			});
		} catch (e) {
			error = errorMessage(e);
		} finally {
			busy = false;
		}
	}
</script>

<form class="flex flex-col gap-6" onsubmit={save}>
	<fieldset class="flex flex-col gap-3">
		<legend class="mb-2 font-semibold">Alert on</legend>
		<label class="flex items-center gap-2 text-sm">
			<Checkbox bind:checked={incidents} /> Incidents
		</label>
		<label class="flex items-center gap-2 text-sm">
			<Checkbox bind:checked={maintenances} /> Scheduled maintenance
		</label>
	</fieldset>

	<fieldset class="flex flex-col gap-3">
		<legend class="mb-2 font-semibold">Components</legend>
		<label class="flex items-center gap-2 text-sm">
			<input type="radio" name="mode" checked={all} onchange={() => (all = true)} />
			All components, including ones added later
		</label>
		<label class="flex items-center gap-2 text-sm">
			<input
				type="radio"
				name="mode"
				checked={!all}
				disabled={!hasComponents}
				onchange={() => (all = false)}
			/>
			Choose components
		</label>

		{#if !all}
			<div class="flex flex-col gap-3 rounded-xl border p-3">
				<Input
					type="search"
					placeholder="Filter components"
					aria-label="Filter components"
					bind:value={filter}
					onkeydown={(e) => {
						if (e.key === 'Enter') e.preventDefault(); // would submit the form
					}}
				/>
				<div class="flex max-h-80 flex-col gap-2 overflow-y-auto">
					{#each groups as group (group.id)}
						{@const whole = groupIds.includes(group.id)}
						<div class="flex flex-col gap-2">
							<label class="flex items-center gap-2 text-sm font-medium">
								<Checkbox
									bind:checked={() => whole, (on) => toggleGroup(group, on)}
									indeterminate={!whole &&
										group.components.some((c) => componentIds.includes(c.id))}
								/>
								{group.name || 'Unnamed group'}
							</label>
							{#each group.components.filter((c) => matchesComponent(c) || matches(group.name)) as c (c.id)}
								<label class="flex items-center gap-2 pl-6 text-sm">
									<Checkbox
										disabled={whole}
										bind:checked={
											() => whole || componentIds.includes(c.id),
											(on) => (componentIds = toggle(componentIds, c.id, on))
										}
									/>
									{c.name}
								</label>
							{/each}
						</div>
					{/each}
					{#each ungrouped as c (c.id)}
						<label class="flex items-center gap-2 text-sm">
							<Checkbox
								bind:checked={
									() => componentIds.includes(c.id),
									(on) => (componentIds = toggle(componentIds, c.id, on))
								}
							/>
							{c.name}
						</label>
					{/each}
					{#if !groups.length && !ungrouped.length}
						<p class="text-sm text-muted-foreground">No components match “{filter}”.</p>
					{/if}
				</div>
			</div>
		{/if}
	</fieldset>

	<FormError message={error} />
	<div class="flex justify-end gap-2 border-t pt-4">
		<Button variant="outline" href={cancelHref}>Cancel</Button>
		<Button type="submit" disabled={busy}>
			{#if busy}<Spinner />{/if}
			{submit}
		</Button>
	</div>
</form>
