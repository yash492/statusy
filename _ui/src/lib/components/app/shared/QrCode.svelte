<script lang="ts">
	import qrcode from 'qrcode-generator';

	/** Drawn here in the browser, so `value` is never sent anywhere. */
	let { value, label }: { value: string; label: string } = $props();

	const QUIET = 4;
	const code = $derived.by(() => {
		const qr = qrcode(0, 'M');
		qr.addData(value);
		qr.make();
		const count = qr.getModuleCount();
		let path = '';
		for (let row = 0; row < count; row++) {
			for (let col = 0; col < count; col++) {
				if (qr.isDark(row, col)) path += `M${col + QUIET} ${row + QUIET}h1v1h-1z`;
			}
		}
		return { path, size: count + QUIET * 2 };
	});
</script>

<svg
	viewBox="0 0 {code.size} {code.size}"
	class="size-48 rounded-md bg-white"
	role="img"
	aria-label={label}
	shape-rendering="crispEdges"
>
	<path d={code.path} fill="black" />
</svg>
