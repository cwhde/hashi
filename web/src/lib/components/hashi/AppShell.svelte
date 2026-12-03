<script lang="ts">
	import { every } from '#lib/poll.ts';
	import { onMount, type Snippet } from 'svelte';
	import { page } from '$app/state';
	import { afterNavigate, goto } from '$app/navigation';
	import { pendingPlans } from '#lib/sync-pending.svelte.ts';
	import { vaultState } from '#lib/vault.svelte.ts';
	import { lockdown } from '#lib/lockdown.svelte.ts';
	import VaultUnlockDialog from '#lib/components/hashi/VaultUnlockDialog.svelte';
	import LeaveDialog from '#lib/components/hashi/LeaveDialog.svelte';
	import { nav as designNav, liveNav, setupNav } from '#lib/design/nav.ts';
	import { session, setupServices } from '#lib/auth/session.svelte.ts';
	import { time } from '#lib/format.ts';
	import { theme, themes, customVars } from '#lib/theme.svelte.ts';
	import { cn } from '#lib/utils.ts';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.ts';
	import * as Sheet from '#lib/components/ui/sheet/index.ts';
	import SearchDialog from '#lib/components/hashi/SearchDialog.svelte';
	import { Button } from '#lib/components/ui/button/index.ts';
	import {
		Pin,
		PinOff,
		Search,
		GitPullRequestArrow,
		LockOpen,
		Lock,
		Fingerprint,
		Menu,
		Palette,
		LogOut,
		KeyRound,
		Shield,
		ShieldAlert,
		ShieldX
	} from '@lucide/svelte';

	// live: the real admin app (session from the server, only built pages). Without it the shell shows mock data (/design).
	let { children, live }: { children: Snippet; live?: { onSignOut: () => void } } = $props();
	const nav = $derived(live ? (setupServices(session.current) ? setupNav : liveNav) : designNav);
	// The pending-changes count in the live app: on load (the shell mounts after the first navigation has finished), on
	// every navigation, and every 30 s, because plans also appear from background sync while a page stays open. The (app)
	// layout applies the saved theme.
	const refreshPending = () => {
		if (live) {
			pendingPlans.refresh().catch(() => {});
			vaultState.refresh().catch(() => {});
			lockdown.refresh().catch(() => {});
		}
	};
	const vault = $derived(vaultState.current);
	let unlockOpen = $state(false);
	// The design mock shows Level 1 so both colours can be seen.
	const lock = $derived(
		live ? lockdown.current : { level: 1 as const, private_source: true, sign_in_ready: true }
	);
	const lockLevels = [
		{ level: 0, name: 'Off' },
		{ level: 1, name: 'Level 1' },
		{ level: 2, name: 'Level 2' }
	] as const;
	afterNavigate(refreshPending);
	onMount(() => {
		refreshPending();
		return every(30_000, refreshPending);
	});
	const s = $derived(session.current);

	// Rail is 64px; hovering expands it over the content, pinning reserves 240px (10-ui.md §3).
	let pinned = $state(readPinned());
	let hovering = $state(false);
	let mobileOpen = $state(false);
	let searchOpen = $state(false);
	const expanded = $derived(pinned || hovering);

	function readPinned() {
		try {
			return (
				typeof localStorage !== 'undefined' && localStorage.getItem('hashi.nav.pinned') === '1'
			);
		} catch {
			return false;
		}
	}
	function togglePin() {
		pinned = !pinned;
		try {
			localStorage.setItem('hashi.nav.pinned', pinned ? '1' : '0');
		} catch {
			// storage blocked: the choice lasts for this page view
		}
	}

	// Pages reached from the top bar rather than the navigation.
	const extraTitles: Record<string, string> = {
		'/design/changes': 'Pending changes',
		'/changes': 'Pending changes',
		'/design/states': 'States'
	};
	const current = $derived(
		nav
			.flatMap((g) => g.items)
			.find((i) => page.url.pathname === i.href || page.url.pathname.startsWith(i.href + '/'))
	);

	function onKey(e: KeyboardEvent) {
		if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
			e.preventDefault();
			searchOpen = !searchOpen;
		}
	}
</script>

<svelte:window onkeydown={onKey} />

{#snippet navList(full: boolean)}
	<nav aria-label="Main" class="flex flex-col gap-4 px-2.5 py-3">
		{#each nav as section, si (si)}
			<div class="flex flex-col gap-0.5">
				{#if section.group}
					<!-- Same height open and closed, so the items never move when the bar expands (bug 1). -->
					<div class="flex h-6 items-center px-2.5 text-2xs font-medium text-muted-foreground">
						{#if full}{section.group}{:else}<span class="sr-only">{section.group}</span><span
								aria-hidden="true"
								class="h-px w-full bg-border"
							></span>{/if}
					</div>
				{/if}
				{#each section.items as item (item.href)}
					{@const active = current?.href === item.href}
					<a
						href={item.href}
						onclick={() => (mobileOpen = false)}
						aria-current={active ? 'page' : undefined}
						title={full ? undefined : item.label}
						class={cn(
							'flex h-9 items-center gap-3 rounded-[10px] px-2.5 text-md transition-colors',
							active
								? 'bg-surface-2 font-medium text-foreground'
								: 'text-muted-foreground hover:bg-surface-2/60 hover:text-foreground'
						)}
					>
						<item.icon
							class={cn('size-[18px] shrink-0', active && 'text-primary')}
							strokeWidth={1.75}
						/>
						<span class={cn('truncate', !full && 'sr-only')}>{item.label}</span>
					</a>
				{/each}
			</div>
		{/each}
	</nav>
{/snippet}

{#snippet brand(full: boolean)}
	<a
		href={live ? '/' : '/design'}
		class="flex h-13 shrink-0 items-center gap-2.5 px-4.5"
		aria-label={live ? 'Hashi home' : 'Hashi design index'}
	>
		<span
			class="grid size-7 shrink-0 place-items-center rounded-lg bg-primary text-lg font-semibold text-primary-foreground"
			>橋</span
		>
		{#if full}<span class="text-lg font-semibold tracking-[-0.01em]">Hashi</span>{/if}
	</a>
{/snippet}

<div class="min-h-dvh bg-background">
	<!-- Desktop rail -->
	<aside
		class={cn(
			'fixed inset-y-0 left-0 z-40 hidden flex-col border-r bg-sidebar transition-[width] duration-150 md:flex',
			expanded ? 'w-60' : 'w-16',
			hovering && !pinned && 'shadow-xl shadow-black/20'
		)}
		onmouseenter={() => (hovering = true)}
		onmouseleave={() => (hovering = false)}
		onfocusin={() => (hovering = true)}
		onfocusout={() => (hovering = false)}
	>
		{@render brand(expanded)}
		<div class="min-h-0 flex-1 overflow-x-hidden overflow-y-auto">{@render navList(expanded)}</div>
		<div class="border-t p-2.5">
			<button
				onclick={togglePin}
				class="flex h-9 w-full items-center gap-3 rounded-[10px] px-2.5 text-md text-muted-foreground hover:bg-surface-2/60 hover:text-foreground"
				aria-pressed={pinned}
			>
				{#if pinned}<PinOff class="size-[18px] shrink-0" strokeWidth={1.75} />{:else}<Pin
						class="size-[18px] shrink-0"
						strokeWidth={1.75}
					/>{/if}
				<span class={cn(!expanded && 'sr-only')}
					>{pinned ? 'Unpin navigation' : 'Keep navigation open'}</span
				>
			</button>
		</div>
	</aside>

	<div
		class={cn(
			'flex min-h-dvh flex-col transition-[padding] duration-150',
			pinned ? 'md:pl-60' : 'md:pl-16'
		)}
	>
		<header
			class="sticky top-0 z-30 flex h-13 items-center gap-2 border-b bg-background/90 px-3 backdrop-blur-sm md:px-5"
		>
			<Sheet.Root bind:open={mobileOpen}>
				<Sheet.Trigger>
					{#snippet child({ props })}
						<Button
							{...props}
							variant="ghost"
							size="icon"
							class="md:hidden"
							aria-label="Open navigation"><Menu /></Button
						>
					{/snippet}
				</Sheet.Trigger>
				<Sheet.Content side="left" class="w-72 bg-sidebar p-0">
					<Sheet.Title class="sr-only">Navigation</Sheet.Title>
					{@render brand(true)}
					{@render navList(true)}
				</Sheet.Content>
			</Sheet.Root>

			<div class="min-w-0 flex-1 truncate text-md font-medium">
				{current?.label ?? extraTitles[page.url.pathname] ?? 'Hashi'}
			</div>

			<button
				onclick={() => (searchOpen = true)}
				class="hidden h-8 w-40 items-center gap-2 rounded-[10px] border bg-surface px-2.5 text-md text-muted-foreground hover:text-foreground lg:flex"
			>
				<Search class="size-4" />
				<span class="flex-1 text-left">Search</span>
				<kbd class="text-2xs">⌘K</kbd>
			</button>
			<Button
				variant="ghost"
				size="icon"
				class="lg:hidden"
				aria-label="Search"
				onclick={() => (searchOpen = true)}><Search /></Button
			>

			{#if live}<a
					href="/changes"
					class={cn(
						'flex h-8 items-center gap-1.5 rounded-[10px] border px-2.5 text-md font-medium',
						pendingPlans.count > 0
							? 'border-warn/30 bg-warn/10 text-warn-text hover:bg-warn/15'
							: 'text-muted-foreground hover:text-foreground'
					)}
				>
					<GitPullRequestArrow class="size-4" />
					<span class="tnum">{pendingPlans.count}</span><span class="sr-only xl:not-sr-only"
						>{pendingPlans.count === 1 ? 'pending change' : 'pending changes'}</span
					>
				</a>{:else if !live}<a
					href="/design/changes"
					class="flex h-8 items-center gap-1.5 rounded-[10px] border border-warn/30 bg-warn/10 px-2.5 text-md font-medium text-warn-text hover:bg-warn/15"
				>
					<GitPullRequestArrow class="size-4" />
					<span class="tnum">2</span><span class="sr-only xl:not-sr-only">pending changes</span>
				</a>{/if}

			{#if !live || vault?.locked === false}
				<span
					class="flex size-8 items-center justify-center rounded-[10px]"
					title="Vault unlocked · {vault?.mode ?? 'service'} mode"
				>
					<LockOpen class="size-4 text-ok-text" /><span class="sr-only">Vault unlocked</span>
				</span>
			{:else if vault?.locked}
				<button
					type="button"
					class="flex size-8 items-center justify-center rounded-[10px] text-warn-text hover:bg-surface-2"
					title="Vault locked · strict mode"
					onclick={() => (unlockOpen = true)}
				>
					<Lock class="size-4" /><span class="sr-only">Vault locked</span>
				</button>
			{/if}

			{#if lock}<DropdownMenu.Root>
					<DropdownMenu.Trigger>
						{#snippet child({ props })}
							<Button
								{...props}
								variant="ghost"
								size="icon"
								aria-label="Lockdown"
								title="Lockdown: {lockLevels[lock.level].name}"
								class={cn(
									lock.level === 1 && 'bg-warn/10 text-warn-text hover:bg-warn/15',
									lock.level === 2 && 'bg-bad/10 text-bad-text hover:bg-bad/15'
								)}
								>{#if lock.level === 2}<ShieldX />{:else if lock.level === 1}<ShieldAlert
									/>{:else}<Shield />{/if}</Button
							>
						{/snippet}
					</DropdownMenu.Trigger>
					<DropdownMenu.Content align="end" class="w-48">
						<DropdownMenu.Label>Lockdown</DropdownMenu.Label>
						<DropdownMenu.RadioGroup
							value={String(lock.level)}
							onValueChange={(v) => {
								if (live) void lockdown.set(Number(v) as 0 | 1 | 2);
							}}
						>
							{#each lockLevels as l (l.level)}
								<DropdownMenu.RadioItem
									value={String(l.level)}
									disabled={lockdown.busy ||
										(l.level === 1 && !lock.sign_in_ready) ||
										(l.level === 2 && !lock.private_source && lock.level !== 2)}
								>
									{l.name}
								</DropdownMenu.RadioItem>
							{/each}
						</DropdownMenu.RadioGroup>
						{#if lockdown.error}<p role="alert" class="px-2 py-1.5 text-xs text-bad-text">
								{lockdown.error}
							</p>{/if}
					</DropdownMenu.Content>
				</DropdownMenu.Root>{/if}

			<DropdownMenu.Root>
				<DropdownMenu.Trigger>
					{#snippet child({ props })}
						<Button {...props} variant="ghost" size="icon" aria-label="Theme"><Palette /></Button>
					{/snippet}
				</DropdownMenu.Trigger>
				<DropdownMenu.Content align="end" class="w-48">
					<DropdownMenu.Label>Theme</DropdownMenu.Label>
					<DropdownMenu.RadioGroup
						value={theme.current}
						onValueChange={(v) => void theme.save(v as typeof theme.current)}
					>
						{#each themes as t (t.id)}
							<DropdownMenu.RadioItem value={t.id}>
								<span
									data-theme={t.id}
									class="flex h-4 w-6 items-center justify-end rounded-sm border bg-card px-0.5"
								>
									<span class="size-2 rounded-full bg-primary"></span>
								</span>
								{t.name}
							</DropdownMenu.RadioItem>
						{/each}
						{#if theme.custom}<DropdownMenu.RadioItem value="custom">
								<span
									style={Object.entries(customVars(theme.custom))
										.map(([k, v]) => `${k}:${v}`)
										.join(';')}
									data-theme="custom"
									class="flex h-4 w-6 items-center justify-end rounded-sm border bg-card px-0.5"
								>
									<span class="size-2 rounded-full bg-primary"></span>
								</span>
								Custom
							</DropdownMenu.RadioItem>{/if}
					</DropdownMenu.RadioGroup>
				</DropdownMenu.Content>
			</DropdownMenu.Root>

			<DropdownMenu.Root>
				<DropdownMenu.Trigger>
					{#snippet child({ props })}
						<button
							{...props}
							class="grid size-8 place-items-center rounded-full border bg-surface-2 text-xs font-semibold"
							aria-label="Account">A</button
						>
					{/snippet}
				</DropdownMenu.Trigger>
				<DropdownMenu.Content align="end" class="w-56">
					<DropdownMenu.Label class="font-normal">
						<div class="text-md font-medium">Admin</div>
						<div class="text-xs text-muted-foreground">
							{#if live}Session ends {time(s?.absolute_expires_at)} · bound to {s?.bound_ip}{:else}Session
								ends 19:10 · bound to 192.0.2.10{/if}
						</div>
					</DropdownMenu.Label>
					<DropdownMenu.Separator />
					<DropdownMenu.Item onSelect={() => live && goto('/settings?category=security')}
						><KeyRound />Passkeys and sessions</DropdownMenu.Item
					>
					<DropdownMenu.Item onSelect={() => live?.onSignOut()}
						><LogOut />Sign out</DropdownMenu.Item
					>
				</DropdownMenu.Content>
			</DropdownMenu.Root>
		</header>

		<main class="mx-auto w-full max-w-[1480px] flex-1 px-4 py-6 md:px-8">
			{#if live && vault?.locked}
				<div
					role="status"
					class="mb-5 flex flex-wrap items-center gap-3 rounded-2xl border border-warn/30 bg-warn/10 px-4 py-3 text-md"
				>
					<Lock class="size-4 text-warn-text" />
					<span class="min-w-0 flex-1"><span class="font-medium">Vault locked</span></span>
					<Button size="sm" onclick={() => (unlockOpen = true)}><Fingerprint />Unlock</Button>
				</div>
			{/if}
			{@render children()}
		</main>
	</div>
</div>

{#if live}<VaultUnlockDialog bind:open={unlockOpen} /><LeaveDialog />{/if}

<SearchDialog bind:open={searchOpen} pages={nav.flatMap((g) => g.items)} live={!!live} />
