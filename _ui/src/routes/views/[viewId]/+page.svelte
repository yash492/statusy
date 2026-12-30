<script lang="ts">
	import { page } from '$app/state';
	import ViewHeader from '#lib/components/app/views/ViewHeader.svelte';
	import { views } from '#lib/views.svelte.js';

	// The layout remounts this page when the view changes, and only renders it once the view is known.
	const viewId = page.params.viewId!;
	const view = $derived(views.data!.find((v) => v.public_id === viewId)!);
</script>

<ViewHeader {view} />
