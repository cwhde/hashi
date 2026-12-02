<script lang="ts">
	// A new firewall host (02 §1 step 6, 05 §2): the host key is shown and pinned only after the admin compares it;
	// saving validates over SSH read-only. A host behind a router may have a login too, for scripts and its facts
	// (05 §1.1, bug 213). With `existing`, only the login is asked for and added to that host.
	import Choice from '#lib/components/hashi/Choice.svelte';
	import { onMount, untrack } from 'svelte';
	import { pulseAgents } from '#lib/pulseAgents.svelte.ts';
	import { Button } from '#lib/components/ui/button/index.ts';
	import { Input } from '#lib/components/ui/input/index.ts';
	import { Label } from '#lib/components/ui/label/index.ts';
	import { Switch } from '#lib/components/ui/switch/index.ts';
	import Mono from '#lib/components/hashi/Mono.svelte';
	import { ShieldCheck } from '@lucide/svelte';
	import KeyAccess, { accessBody, newAccess } from './KeyAccess.svelte';
	import type { Schemas } from '#lib/api/client.ts';
	import {
		firewallInput,
		lines,
		subnetOf,
		type FirewallHost,
		type FirewallInput
	} from '#lib/firewall.ts';

	type Props = {
		/** The Traefik hosts to pick from; the first is the default. */
		conns: Schemas['TraefikConnection'][];
		/** Existing firewall hosts: a host behind a router can enter through one of them. */
		hosts: Schemas['FirewallHost'][];
		busy: boolean;
		scan: (host: string, port: number) => Promise<Schemas['HostKey'] | undefined>;
		save: (body: FirewallInput) => Promise<void>;
		publicKey: string;
		/** Adds Hashi's key with a one-time credential; false when it failed and the parent shows why. */
		install: (body: Schemas['KeyInstallInput']) => Promise<boolean>;
		/** A host behind a router that gets a login: only the login fields show. */
		existing?: FirewallHost;
	};
	let { conns, hosts, busy, scan, save, publicKey, install, existing }: Props = $props();
	const addrOf = (c: Schemas['TraefikConnection'] | undefined) => c?.internal_ip || c?.host || '';
	let access = $state(newAccess());

	let form = $state({
		name: '',
		mode: 'managed' as FirewallInput['edge_mode'],
		host: '',
		port: 22,
		user: 'root',
		auth: 'hashi_key' as NonNullable<FirewallInput['auth']>,
		credential: '',
		passphrase: '',
		traefikId: untrack(() => conns[0]?.id ?? ''),
		traefikIp: untrack(() => addrOf(conns[0])),
		subnets: untrack(() => subnetOf(addrOf(conns[0]))),
		publicIp: '',
		agent: '',
		entry: '',
		ssh: untrack(() => !!existing)
	});
	const login = $derived(form.mode === 'managed' || form.ssh);
	onMount(() => void pulseAgents.load());
	// Another Traefik means another network: its address and subnet follow, the admin can still edit both.
	function pickTraefik() {
		const a = addrOf(conns.find((c) => c.id === form.traefikId));
		form.traefikIp = a;
		form.subnets = subnetOf(a);
	}
	let scanned = $state<Schemas['HostKey'] | null>(null);
	let rejected = $state(false);

	const loginBody = (key?: string) => ({
		host: login ? form.host.trim() : undefined,
		port: login ? Number(form.port) : undefined,
		user: login ? form.user.trim() : undefined,
		auth: login ? form.auth : undefined,
		credential: login && form.auth !== 'hashi_key' ? form.credential : undefined,
		passphrase: login && form.auth === 'private_key' ? form.passphrase || undefined : undefined,
		host_key: key
	});
	const body = (key?: string): FirewallInput =>
		existing ? { ...firewallInput(existing), ...loginBody(key) } : newBody(key);
	const newBody = (key?: string): FirewallInput => ({
		...loginBody(key),
		name: form.name.trim(),
		edge_mode: form.mode,
		traefik_connection_id: form.traefikId,
		internal_traefik_ip: form.traefikIp.trim(),
		subnets: lines(form.subnets),
		public_ip_override: (!form.agent && form.publicIp.trim()) || undefined,
		address_agent_id: (form.mode === 'external_nat' && form.agent) || undefined,
		route_via_host_id: form.mode === 'external_nat' ? form.entry : '',
		netbird_mode: 'disabled'
	});

	// The confirmed key is pinned first: a credential only goes to the machine the admin compared.
	async function pin() {
		const key = scanned?.key;
		if (!key) return;
		if (form.auth === 'hashi_key' && access.mode === 'install') {
			const ok = await install({
				host: form.host.trim(),
				port: Number(form.port),
				user: form.user.trim(),
				host_key: key,
				...accessBody(access)
			});
			if (!ok) return;
			// Installed: a retry after a failed save must not ask for the credential again.
			access = { ...access, mode: 'manual', credential: '', passphrase: '' };
		}
		await save(body(key));
	}

	async function submit(e: Event) {
		e.preventDefault();
		rejected = false;
		if (!login) return save(body());
		scanned = (await scan(form.host.trim(), Number(form.port))) ?? null;
	}
</script>

<form class="grid max-w-[62ch] gap-3 md:grid-cols-2" onsubmit={submit}>
	{#if !existing}<div class="space-y-1.5">
			<Label for="fw-name">Name</Label>
			<Input id="fw-name" bind:value={form.name} placeholder="edge-a" class="h-10" required />
		</div>
		<div class="space-y-1.5">
			<Label for="fw-mode">Firewall</Label>
			<Choice
				id="fw-mode"
				bind:value={form.mode}
				class="h-10"
				options={[
					{ value: 'managed', label: 'Hashi' },
					{ value: 'external_nat', label: 'My router' }
				]}
			/>
		</div>{/if}
	{#if form.mode === 'external_nat' && !existing}
		<div class="space-y-1.5">
			<Label for="fw-src">Its address comes from</Label>
			<Choice
				id="fw-src"
				bind:value={form.agent}
				class="h-10"
				options={[
					{ value: '', label: 'What I type here' },
					...pulseAgents.list.map((a) => ({ value: a.id, label: `Pulse agent ${a.name}` }))
				]}
			/>
		</div>
		{#if !form.agent}
			<div class="space-y-1.5">
				<Label for="fw-pub">Public address</Label>
				<Input id="fw-pub" bind:value={form.publicIp} class="h-10" required />
			</div>
		{/if}
		{#if hosts.length}
			<div class="space-y-1.5">
				<Label for="fw-entry">Public traffic enters through</Label>
				<Choice
					id="fw-entry"
					bind:value={form.entry}
					class="h-10"
					options={[
						{ value: '', label: 'This host (ports forwarded on its router)' },
						...hosts.map((h) => ({ value: h.id, label: h.name }))
					]}
				/>
			</div>
		{/if}
		<div class="flex items-center justify-between gap-3 md:col-span-2">
			<Label for="fw-ssh">SSH login</Label><Switch id="fw-ssh" bind:checked={form.ssh} />
		</div>
	{/if}
	{#if login}
		<div class="space-y-1.5">
			<Label for="fw-host">SSH address</Label>
			<Input id="fw-host" bind:value={form.host} class="h-10" required />
		</div>
		<div class="grid grid-cols-[6rem_1fr] gap-2">
			<div class="space-y-1.5">
				<Label for="fw-port">Port</Label>
				<Input id="fw-port" bind:value={form.port} inputmode="numeric" class="h-10" />
			</div>
			<div class="space-y-1.5">
				<Label for="fw-user">User</Label>
				<Input id="fw-user" bind:value={form.user} class="h-10" required />
			</div>
		</div>
		<div class="space-y-1.5">
			<Label for="fw-auth">Login</Label>
			<Choice
				id="fw-auth"
				bind:value={form.auth}
				class="h-10"
				options={[
					{ value: 'hashi_key', label: "Hashi's SSH key" },
					{ value: 'private_key', label: 'A private key' },
					{ value: 'password', label: 'A password' }
				]}
			/>
		</div>
		{#if form.auth === 'hashi_key'}
			<KeyAccess bind:access {publicKey} user={form.user} />
		{:else if form.auth === 'password'}
			<div class="space-y-1.5">
				<Label for="fw-cred">Password</Label>
				<Input
					id="fw-cred"
					type="password"
					bind:value={form.credential}
					autocomplete="off"
					class="h-10"
					required
				/>
			</div>
		{:else if form.auth === 'private_key'}
			<div class="space-y-1.5 md:col-span-2">
				<Label for="fw-cred">Private key</Label>
				<textarea
					id="fw-cred"
					bind:value={form.credential}
					rows="4"
					autocomplete="off"
					required
					class="w-full rounded-[10px] border bg-transparent px-3 py-2 font-mono text-sm"
				></textarea>
			</div>
			<div class="space-y-1.5">
				<Label for="fw-pass">Passphrase (if any)</Label>
				<Input
					id="fw-pass"
					type="password"
					bind:value={form.passphrase}
					autocomplete="off"
					class="h-10"
				/>
			</div>
		{/if}
	{/if}
	{#if !existing}{#if conns.length > 1}
			<div class="space-y-1.5">
				<Label for="fw-traefik">Traefik on this network</Label>
				<Choice
					id="fw-traefik"
					bind:value={form.traefikId}
					onchange={pickTraefik}
					class="h-10"
					options={conns.map((c) => ({ value: c.id, label: c.name }))}
				/>
			</div>
		{/if}
		<div class="space-y-1.5">
			<Label for="fw-tip">Traefik's address on this network</Label>
			<Input id="fw-tip" bind:value={form.traefikIp} class="h-10" required />
		</div>
		<div class="space-y-1.5">
			<Label for="fw-sub">Networks behind this host</Label>
			<Input
				id="fw-sub"
				bind:value={form.subnets}
				placeholder="10.40.4.0/24"
				class="h-10"
				required
			/>
		</div>{/if}
	<div class="md:col-span-2">
		<Button type="submit" disabled={busy}>
			{#if login}{busy ? 'Connecting…' : 'Read the host key'}{:else}Save{/if}
		</Button>
	</div>
</form>

{#if scanned}
	<div class="mt-5 max-w-[62ch] rounded-2xl border border-primary/40 bg-primary/[0.06] p-4">
		<div class="flex items-center gap-2 text-md font-medium">
			<ShieldCheck class="size-4" />Confirm this host key
		</div>
		<Mono class="mt-3 block rounded-lg bg-surface-2 px-3 py-2"
			>{scanned.type} {scanned.fingerprint}</Mono
		>
		<div class="mt-3 flex gap-2">
			<Button size="sm" disabled={busy} onclick={pin}>
				{busy ? 'Checking the host…' : 'It matches, pin it'}
			</Button>
			<Button size="sm" variant="ghost" onclick={() => ((scanned = null), (rejected = true))}
				>It doesn't match</Button
			>
		</div>
	</div>
{:else if rejected}
	<p
		role="alert"
		class="mt-5 max-w-[62ch] rounded-2xl border border-bad/30 bg-bad/10 p-4 text-md text-bad-text"
	>
		Key mismatch: stopped
	</p>
{/if}
