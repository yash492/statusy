<script lang="ts">
	import ChevronDown from '@lucide/svelte/icons/chevron-down';
	import LogOut from '@lucide/svelte/icons/log-out';
	import User from '@lucide/svelte/icons/user';
	import { toast } from 'svelte-sonner';
	import { errorMessage } from '#lib/api.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import { session, signOut } from '#lib/session.svelte.js';
</script>

<DropdownMenu.Root>
	<DropdownMenu.Trigger>
		{#snippet child({ props })}
			<Button variant="ghost" aria-label="Account menu" {...props}>
				<User class="sm:hidden" />
				<span class="hidden max-w-40 truncate sm:inline">{session.me?.name}</span>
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
		<DropdownMenu.Item onSelect={() => signOut().catch((e) => toast.error(errorMessage(e)))}>
			<LogOut />
			Sign out
		</DropdownMenu.Item>
	</DropdownMenu.Content>
</DropdownMenu.Root>
