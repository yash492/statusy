<script lang="ts">
	import { resolve } from '$app/paths';
	import Bot from '@lucide/svelte/icons/bot';
	import ChevronDown from '@lucide/svelte/icons/chevron-down';
	import KeyRound from '@lucide/svelte/icons/key-round';
	import LogOut from '@lucide/svelte/icons/log-out';
	import Settings from '@lucide/svelte/icons/settings';
	import Shield from '@lucide/svelte/icons/shield';
	import User from '@lucide/svelte/icons/user';
	import Users from '@lucide/svelte/icons/users';
	import { toast } from 'svelte-sonner';
	import { errorMessage } from '#lib/api.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import { can, session, signOut } from '#lib/session.svelte.js';

	const links = $derived(
		[
			{ href: resolve('/profile'), label: 'Profile', icon: User, show: true, desktopOnly: false },
			{
				href: resolve('/settings/mcp'),
				label: 'MCP',
				icon: Bot,
				show: can('views:get'),
				desktopOnly: false
			},
			{
				href: resolve('/users'),
				label: 'Users',
				icon: Users,
				show: can('users:get'),
				desktopOnly: true
			},
			{
				href: resolve('/roles'),
				label: 'Roles',
				icon: Shield,
				show: can('roles:get'),
				desktopOnly: true
			},
			{
				href: resolve('/settings/sso'),
				label: 'SSO settings',
				icon: KeyRound,
				show: can('settings:get'),
				desktopOnly: true
			}
		].filter((link) => link.show)
	);
</script>

<DropdownMenu.Root>
	<DropdownMenu.Trigger>
		{#snippet child({ props })}
			<Button variant="ghost" aria-label="Settings" {...props}>
				<Settings />
				<span class="hidden sm:inline">Settings</span>
				<ChevronDown class="hidden sm:block" />
			</Button>
		{/snippet}
	</DropdownMenu.Trigger>
	<DropdownMenu.Content align="end" class="w-56">
		<DropdownMenu.Group>
			<DropdownMenu.Label>
				<p class="truncate text-sm text-foreground">{session.me?.name}</p>
				<p class="truncate">{session.me?.role.name}</p>
			</DropdownMenu.Label>
		</DropdownMenu.Group>
		<DropdownMenu.Separator />
		<DropdownMenu.Group>
			{#each links as link (link.href)}
				<DropdownMenu.Item class={link.desktopOnly ? 'hidden sm:flex' : ''}>
					{#snippet child({ props })}
						<a href={link.href} {...props}>
							<link.icon />
							{link.label}
						</a>
					{/snippet}
				</DropdownMenu.Item>
			{/each}
		</DropdownMenu.Group>
		<DropdownMenu.Separator />
		<DropdownMenu.Item onSelect={() => signOut().catch((e) => toast.error(errorMessage(e)))}>
			<LogOut />
			Sign out
		</DropdownMenu.Item>
	</DropdownMenu.Content>
</DropdownMenu.Root>
