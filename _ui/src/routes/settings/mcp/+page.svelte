<script lang="ts">
	import { untrack } from 'svelte';
	import { toast } from 'svelte-sonner';
	import { api } from '#lib/api.js';
	import CopyField from '#lib/components/app/shared/CopyField.svelte';
	import NoAccess from '#lib/components/app/shared/NoAccess.svelte';
	import Page from '#lib/components/app/shared/Page.svelte';
	import UserDialog from '#lib/components/app/users/UserDialog.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { resource } from '#lib/resource.svelte.js';
	import { can } from '#lib/session.svelte.js';

	const url = `${location.origin}/mcp`;

	// Assigning a role needs the list of roles too.
	const canCreate = $derived(can('users:manage') && can('roles:get'));
	const roles = resource(async () => (await api.roles()).roles);
	$effect(() => {
		if (canCreate) untrack(() => void roles.reload());
	});

	let creating = $state(false);
	let created = $state<{ name: string; token: string }>();
	const token = $derived(created?.token ?? '<token>');

	type Client = { name: string; where: string; code: string };
	const clients = $derived<Client[]>([
		{
			name: 'Prompt',
			where: 'Paste this into an assistant that can run commands. It connects itself.',
			code: `Connect yourself to my Statusy MCP server, so you can tell me which services are down.

Name: statusy
URL: ${url}
Transport: Streamable HTTP
Header: Authorization: Bearer ${token}
${created ? '' : '\nI have not given you the token yet. Ask me for it first.\n'}
Add it to my user settings, not to this project, so the token stays out of the repository.
- Claude Code: run claude mcp add --transport http --scope user statusy ${url} --header "Authorization: Bearer ${token}"
- Cursor: add it under mcpServers in ~/.cursor/mcp.json as "statusy", with "url" and "headers". Keep the servers already there.
- Anything else: use your own way to add a remote MCP server.

Then check that it connects, and tell me if I need to restart you. Don't repeat the token in your answer.`
		},
		{
			name: 'Claude Code',
			where: 'Run this in a terminal, then type /mcp in Claude Code to check the connection.',
			code: `claude mcp add --transport http --scope user statusy ${url} --header "Authorization: Bearer ${token}"`
		},
		{
			name: 'Cursor',
			where: 'Add this to ~/.cursor/mcp.json, then check that statusy is on in the MCP settings.',
			code: JSON.stringify(
				{ mcpServers: { statusy: { url, headers: { Authorization: `Bearer ${token}` } } } },
				null,
				2
			)
		},
		{
			name: 'Other',
			where: 'Any client that speaks MCP over HTTP and can send a header works. Give it these.',
			code: `URL: ${url}\nTransport: Streamable HTTP\nHeader: Authorization: Bearer ${token}`
		}
	]);
	let chosen = $state(0);
	const client = $derived(clients[chosen]);

	async function copy() {
		try {
			await navigator.clipboard.writeText(client.code);
			toast.success('Copied.');
		} catch {
			toast.error("Couldn't copy. Select the text instead.");
		}
	}
</script>

<Page
	title="MCP"
	description="Let an AI assistant read your views, service statuses and incidents."
>
	{#if !can('views:get')}
		<NoAccess what="MCP" />
	{:else}
		<div class="flex max-w-2xl flex-col gap-8">
			<section class="flex flex-col gap-3">
				<h2 class="font-medium">1. Get a token</h2>
				{#if created}
					<CopyField label="Token for {created.name}" value={created.token} />
					<p class="text-sm text-muted-foreground">
						Copy it now. It won't be shown again. The steps below already have it.
					</p>
				{:else}
					<p class="text-sm text-muted-foreground">
						The assistant signs in as an API user. A role that can only see views is enough, because
						MCP never changes anything.
					</p>
					{#if canCreate}
						<div class="flex flex-wrap items-center gap-3">
							<Button disabled={!roles.data} onclick={() => (creating = true)}>Create token</Button>
							<p class="text-sm text-muted-foreground">Or use one you already have.</p>
						</div>
						{#if roles.error}
							<p class="text-sm text-destructive">
								{roles.error}
								<button type="button" class="underline" onclick={roles.reload}>Try again</button>
							</p>
						{/if}
					{:else}
						<p class="text-sm">Ask someone who manages users for an API user's token.</p>
					{/if}
				{/if}
			</section>

			<section class="flex flex-col gap-3">
				<h2 class="font-medium">2. Connect your assistant</h2>
				<div class="flex flex-wrap gap-2" role="group" aria-label="Assistant">
					{#each clients as { name }, i (name)}
						<Button
							size="sm"
							variant={i === chosen ? 'secondary' : 'ghost'}
							aria-pressed={i === chosen}
							onclick={() => (chosen = i)}
						>
							{name}
						</Button>
					{/each}
				</div>
				<p class="text-sm text-muted-foreground">{client.where}</p>
				<pre
					class="rounded-md border bg-muted/50 p-3 font-mono text-xs wrap-anywhere whitespace-pre-wrap">{client.code}</pre>
				<div><Button variant="outline" onclick={copy}>Copy</Button></div>
				<p class="text-sm text-muted-foreground">
					Claude on the web, desktop and mobile mostly can't connect yet. They need a sign-in that
					Statusy doesn't have.
				</p>
			</section>

			<section class="flex flex-col gap-3">
				<h2 class="font-medium">3. Try it</h2>
				<p class="text-sm text-muted-foreground">
					Ask “Is anything down in Statusy?” or “What incidents did GitHub have this month?”
				</p>
			</section>
		</div>
	{/if}
</Page>

{#if creating}
	<UserDialog
		newType="api"
		roles={roles.data}
		ontoken={(name, token) => (created = { name, token })}
		onsaved={() => {}}
		onclose={() => (creating = false)}
	/>
{/if}
