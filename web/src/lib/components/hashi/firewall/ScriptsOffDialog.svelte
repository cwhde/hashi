<script lang="ts">
	// A host's login going, or the host itself (09 §1, bug 213): names each script it touches and what happens to it
	// (10c §5). A host Hashi can't reach asks again, because its script files stay on it.
	import * as AlertDialog from '#lib/components/ui/alert-dialog/index.ts';
	import { Button } from '#lib/components/ui/button/index.ts';
	import { api, isProblem, problemText, type Schemas } from '#lib/api/client.ts';

	let {
		open = $bindable(false),
		id,
		title,
		note = '',
		verb,
		run
	}: {
		open?: boolean;
		id: string;
		title: string;
		/** What else goes or stays, shown under the title. */
		note?: string;
		verb: string;
		/** Removes; force goes ahead on a host that can't be reached. Throws the server's problem. */
		run: (force: boolean) => Promise<void>;
	} = $props();

	const effectText: Record<string, string> = {
		off: 'off',
		dropped: 'other hosts only',
		stops: 'stops on this host'
	};
	let scripts = $state<Schemas['ScriptImpactList']['scripts']>([]);
	let unreachable = $state('');
	let error = $state('');
	let busy = $state(false);
	$effect(() => {
		if (!open) return;
		unreachable = '';
		error = '';
		scripts = [];
		void api
			.GET('/api/firewall/hosts/{id}/script-impact', { params: { path: { id } } })
			.then((r) => (scripts = r.data?.scripts ?? []));
	});
	async function go() {
		busy = true;
		error = '';
		try {
			await run(!!unreachable);
			open = false;
		} catch (e) {
			if (!unreachable && isProblem(e, '/problems/host-unreachable')) unreachable = problemText(e);
			else error = problemText(e);
		} finally {
			busy = false;
		}
	}
</script>

<AlertDialog.Root bind:open>
	<AlertDialog.Content>
		<AlertDialog.Header>
			<AlertDialog.Title>{unreachable ? 'Host unreachable' : title}</AlertDialog.Title>
			<AlertDialog.Description
				>{unreachable
					? 'Remote script files will remain on the host.'
					: note}</AlertDialog.Description
			>
		</AlertDialog.Header>
		{#if !unreachable && scripts.length}
			<ul class="space-y-1 text-md" aria-label="Scripts">
				{#each scripts as s (s.id)}
					<li class="flex justify-between gap-4">
						<span>{s.name}</span><span class="text-muted-foreground">{effectText[s.effect]}</span>
					</li>
				{/each}
			</ul>
		{/if}
		{#if unreachable}<p class="text-sm break-words text-muted-foreground">{unreachable}</p>{/if}
		{#if error}<p role="alert" class="text-md text-bad-text">{error}</p>{/if}
		<AlertDialog.Footer>
			<AlertDialog.Cancel>Cancel</AlertDialog.Cancel>
			<Button
				class="border border-bad/30 bg-bad/15 text-bad-text hover:bg-bad/25"
				disabled={busy}
				onclick={go}>{unreachable ? `${verb} anyway` : verb}</Button
			>
		</AlertDialog.Footer>
	</AlertDialog.Content>
</AlertDialog.Root>
