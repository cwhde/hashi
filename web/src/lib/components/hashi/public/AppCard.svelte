<script lang="ts">
	// One card on the public apps page (07 §8): icon, name, address and, with a check, its state; links to the app.
	import AppIcon from '#lib/components/hashi/AppIcon.svelte';
	import PublicState from './PublicState.svelte';

	let {
		href,
		name,
		address,
		icon,
		light,
		mark = false,
		state,
		onclick
	}: {
		href: string;
		name: string;
		address: string;
		icon?: string;
		light?: string;
		mark?: boolean;
		state?: string; // left out when the app has no check
		onclick?: (e: MouseEvent) => void;
	} = $props();
</script>

<!-- The empty touch handler lets iOS Safari show :active, the press feedback on a phone. -->
<a
	{href}
	{onclick}
	ontouchstart={() => {}}
	class="app flex items-center gap-3 rounded-2xl border bg-card p-3.5 outline-none"
>
	<AppIcon {name} {icon} {light} {mark} class="size-10 rounded-xl text-lg" />
	<!-- The state shares the address line, so the name keeps the full width (a cut address matters less than a cut
	     name). -->
	<span class="min-w-0 flex-1"
		><span class="block truncate text-base font-medium">{name}</span><span
			class="flex items-center gap-2"
			><span class="min-w-0 flex-1 truncate text-sm text-muted-foreground">{address}</span
			>{#if state}<PublicState {state} class="shrink-0 text-sm" />{/if}</span
		></span
	>
</a>

<style>
	/* Bug 202, feel D (picked 2026-11-28): pointing at a card tints it, gives it the accent border and lifts it 2 px
	   with a soft shadow; a press sets it down and shrinks it a little. The icon stays still (a moving icon read as a
	   glitch). Only a real pointer gets the hover look: on a phone a tap would leave it stuck on the card, so there the
	   press alone answers (tint, border, shrink). Reduced motion keeps the tint and border only. */
	.app {
		-webkit-tap-highlight-color: transparent;
		transition:
			transform 150ms ease-out,
			box-shadow 150ms ease-out,
			border-color 120ms ease-out,
			background-color 120ms ease-out;
	}
	.app:focus-visible,
	.app:active {
		border-color: color-mix(in oklab, var(--h-accent) 45%, transparent);
		background-color: color-mix(in oklab, var(--h-accent) 5%, var(--color-card));
	}
	.app:focus-visible {
		transform: translateY(-2px);
		box-shadow:
			0 8px 20px -8px rgb(0 0 0 / 0.3),
			0 0 0 3px color-mix(in oklab, var(--h-focus) 50%, transparent);
	}
	@media (hover: hover) and (pointer: fine) {
		.app:hover {
			border-color: color-mix(in oklab, var(--h-accent) 45%, transparent);
			background-color: color-mix(in oklab, var(--h-accent) 5%, var(--color-card));
			transform: translateY(-2px);
			box-shadow: 0 8px 20px -8px rgb(0 0 0 / 0.3);
		}
	}
	.app:active {
		transform: scale(0.98);
		box-shadow: none;
		transition-duration: 80ms;
	}
	@media (prefers-reduced-motion: reduce) {
		.app,
		.app:is(:hover, :focus-visible, :active) {
			transform: none;
			transition-property: border-color, background-color;
		}
	}
</style>
