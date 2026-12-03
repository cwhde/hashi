// The lockdown level (06 §19), shown and switched from the top bar.
import { api, problemText, type Schemas } from '#lib/api/client.ts';
import { withReauth } from '#lib/auth/reauth.ts';

class LockdownStore {
	current = $state<Schemas['Lockdown'] | null>(null);
	busy = $state(false);
	error = $state('');

	async refresh() {
		const res = await api.GET('/api/lockdown');
		if (res.data) this.current = res.data;
	}

	async set(level: 0 | 1 | 2) {
		if (this.busy || this.current?.level === level) return;
		this.busy = true;
		this.error = '';
		try {
			const r = await withReauth(() => api.PUT('/api/lockdown', { body: { level } }));
			this.current = r.lockdown;
		} catch (e) {
			this.error = problemText(e);
		} finally {
			this.busy = false;
		}
	}
}

export const lockdown = new LockdownStore();
