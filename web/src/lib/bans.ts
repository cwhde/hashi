// The abuse engine's ban lengths as Security shows them (06 §5, bug 203).
import type { Schemas } from '#lib/api/client.ts';

/** A length in words: seconds, minutes below 2 h (a whole hour stays hours), then hours (and minutes), then days
 * (and hours). */
export function span(s: number): string {
	if (s >= 86400) {
		const h = Math.round(s / 3600);
		const d = Math.floor(h / 24);
		return h % 24 ? `${d} d ${h % 24} h` : `${d} d`;
	}
	if (s >= 7200 || (s >= 3600 && s % 3600 === 0)) {
		const m = Math.round(s / 60);
		return m % 60 ? `${Math.floor(m / 60)} h ${m % 60} min` : `${m / 60} h`;
	}
	if (s >= 120 || s % 60 === 0) return `${Math.round(s / 60)} min`;
	return `${s} s`;
}

type Ban = Pick<
	Schemas['EngineSettings'],
	'ban_function' | 'ban_base_seconds' | 'ban_k' | 'ban_max_seconds' | 'ban_permanent_after'
>;

/** The first 12 bans (fewer when one turns permanent) and each one's share of the longest: its bar's true length. */
export function banSteps(e: Ban): { text: string; share: number }[] {
	const out: { text: string; share: number }[] = [];
	for (let c = 1; c <= 12; c++) {
		if (e.ban_permanent_after > 0 && c >= e.ban_permanent_after) {
			out.push({ text: 'permanent', share: 1 });
			break;
		}
		const raw =
			e.ban_function === 'constant'
				? e.ban_base_seconds
				: e.ban_function === 'linear'
					? e.ban_base_seconds * (1 + e.ban_k * (c - 1))
					: e.ban_base_seconds * Math.pow(e.ban_k, c - 1);
		const len = Math.min(raw, e.ban_max_seconds);
		out.push({ text: span(len), share: len / e.ban_max_seconds });
	}
	return out;
}
