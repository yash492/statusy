<script lang="ts">
	import { untrack } from 'svelte';
	import { toast } from 'svelte-sonner';
	import { api, errorMessage, type OidcSettings } from '#lib/api.js';
	import CopyField from '#lib/components/app/shared/CopyField.svelte';
	import FormError from '#lib/components/app/shared/FormError.svelte';
	import LoadState from '#lib/components/app/shared/LoadState.svelte';
	import NoAccess from '#lib/components/app/shared/NoAccess.svelte';
	import Page from '#lib/components/app/shared/Page.svelte';
	import * as Alert from '#lib/components/ui/alert/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Checkbox } from '#lib/components/ui/checkbox/index.js';
	import * as Field from '#lib/components/ui/field/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import * as Select from '#lib/components/ui/select/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { resource } from '#lib/resource.svelte.js';
	import { can, isSuperAdmin, isSuperAdminRole, session } from '#lib/session.svelte.js';

	const allowed = $derived(can('settings:get'));
	const canEdit = $derived(isSuperAdmin());

	type Form = Omit<OidcSettings, 'allowed_domains'> & {
		client_secret: string;
		domains: string;
	};
	let form = $state<Form>();
	let error = $state('');
	let busy = $state(false);

	const roles = resource(async () => (can('roles:get') ? (await api.roles()).roles : []));
	const settings = resource(async () => {
		const loaded = await api.oidcSettings();
		fill(loaded);
		return loaded;
	});
	$effect(() => {
		if (!allowed) return;
		// Untracked, so that re-reading the user (after a 403) doesn't reload over the form.
		untrack(() => {
			void settings.reload();
			void roles.reload();
		});
	});

	// The server won't send a stored secret to a different issuer.
	const needsSecret = $derived(
		!form?.client_secret_set || form.provider_url.trim() !== settings.data?.provider_url
	);

	const callback = `${location.origin}/api/auth/oidc/callback`;

	function fill({ allowed_domains, ...rest }: OidcSettings) {
		form = {
			...rest,
			redirect_url: rest.redirect_url || callback,
			client_secret: '',
			domains: allowed_domains.join(', ')
		};
	}

	const domains = $derived(
		(form?.domains ?? '')
			.split(/[\s,]+/)
			.map((d) => d.replace(/^@/, '').toLowerCase())
			.filter(Boolean)
	);
	const openSignUp = $derived(!!form?.enabled && form.auto_create_users && domains.length === 0);
	// Turning password login off needs proof that SSO works: being signed in through it.
	const canDisablePassword = $derived(
		!!settings.data?.disable_password_login || session.me?.method === 'oidc'
	);
	const roleItems = $derived(
		(roles.data ?? [])
			.filter((r) => !isSuperAdminRole(r.id))
			.map((r) => ({ value: String(r.id), label: r.name }))
	);

	async function save(event: SubmitEvent) {
		event.preventDefault();
		if (!form) return;
		busy = true;
		error = '';
		try {
			const body = {
				enabled: form.enabled,
				provider_name: form.provider_name.trim(),
				provider_url: form.provider_url.trim(),
				client_id: form.client_id.trim(),
				client_secret: form.client_secret,
				redirect_url: form.redirect_url.trim(),
				disable_password_login: form.enabled && form.disable_password_login,
				auto_create_users: form.auto_create_users,
				default_role_id: form.default_role_id,
				allowed_domains: domains
			};
			const saved = await api.saveOidcSettings(body);
			settings.set(saved);
			fill(saved);
			toast.success('SSO settings saved.');
		} catch (e) {
			error = errorMessage(e);
		} finally {
			busy = false;
		}
	}
</script>

<Page title="SSO settings" description="Sign in through an OpenID Connect provider.">
	{#if !allowed}
		<NoAccess what="SSO settings" />
	{:else if !form}
		<LoadState error={settings.error} onretry={settings.reload} />
	{:else}
		<form class="max-w-xl" onsubmit={save}>
			<Field.Group>
				{#if !canEdit}
					<Alert.Root>
						<Alert.Description>Only a Super Admin can change these settings.</Alert.Description>
					</Alert.Root>
				{/if}

				<fieldset class="contents" disabled={!canEdit}>
					<label class="flex items-center gap-2 text-sm">
						<Checkbox bind:checked={form.enabled} disabled={!canEdit} /> Enable SSO
					</label>
					<Field.Field>
						<Field.Label for="provider-name">Provider name</Field.Label>
						<Input
							id="provider-name"
							placeholder="Google"
							required={form.enabled}
							bind:value={form.provider_name}
						/>
						<Field.Description>Shown on the sign-in button.</Field.Description>
					</Field.Field>
					<Field.Field>
						<Field.Label for="provider-url">Issuer URL</Field.Label>
						<Input
							id="provider-url"
							type="url"
							placeholder="https://accounts.google.com"
							required={form.enabled}
							bind:value={form.provider_url}
						/>
					</Field.Field>
					<Field.Field>
						<Field.Label for="client-id">Client ID</Field.Label>
						<Input
							id="client-id"
							autocomplete="off"
							required={form.enabled}
							bind:value={form.client_id}
						/>
					</Field.Field>
					<Field.Field>
						<Field.Label for="client-secret">Client secret</Field.Label>
						<Input
							id="client-secret"
							type="password"
							autocomplete="new-password"
							required={form.enabled && needsSecret}
							bind:value={form.client_secret}
						/>
						{#if form.client_secret_set && !needsSecret}
							<Field.Description>Leave blank to keep the current one.</Field.Description>
						{/if}
					</Field.Field>
					<CopyField
						label="Redirect URL, to add at your provider"
						editable
						bind:value={form.redirect_url}
					/>

					<label class="flex items-center gap-2 text-sm">
						<Checkbox bind:checked={form.auto_create_users} disabled={!canEdit} />
						Create an account on first sign-in
					</label>
					<Field.Field>
						<Field.Label for="domains">Allowed email domains</Field.Label>
						<Input id="domains" placeholder="example.com, example.org" bind:value={form.domains} />
						<Field.Description>
							Limits who gets a new account. Existing users are not affected.
						</Field.Description>
					</Field.Field>
					{#if openSignUp}
						<Alert.Root variant="destructive">
							<Alert.Title>Anyone your provider accepts can sign up</Alert.Title>
							<Alert.Description>
								With no allowed domains, every account at the provider gets in. For Google that can
								mean any Google account.
							</Alert.Description>
						</Alert.Root>
					{/if}
					{#if roleItems.length}
						<Field.Field>
							<Field.Label for="default-role">Role for new accounts</Field.Label>
							<Select.Root
								type="single"
								items={roleItems}
								disabled={!canEdit}
								bind:value={
									() => String(form!.default_role_id ?? ''),
									(v) => (form!.default_role_id = Number(v))
								}
							>
								<Select.Trigger id="default-role" class="w-full">
									<Select.Value placeholder="Choose a role" />
								</Select.Trigger>
								<Select.Content>
									{#each roleItems as item (item.value)}
										<Select.Item {...item} />
									{/each}
								</Select.Content>
							</Select.Root>
						</Field.Field>
					{/if}

					<label class="flex items-center gap-2 text-sm">
						<Checkbox
							bind:checked={form.disable_password_login}
							disabled={!canEdit || !form.enabled || !canDisablePassword}
						/>
						Turn off password sign-in
					</label>
					<p class="-mt-4 text-sm text-muted-foreground">
						{#if !canDisablePassword}
							Sign in through SSO first, to prove it works.
						{:else}
							If the provider breaks, run <code>statusy enable-password-login</code> on the server.
						{/if}
					</p>
				</fieldset>

				<FormError message={error} />
				{#if canEdit}
					<div>
						<Button type="submit" disabled={busy}>
							{#if busy}<Spinner />{/if}
							Save
						</Button>
					</div>
				{/if}
			</Field.Group>
		</form>
	{/if}
</Page>
