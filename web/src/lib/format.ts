// Timestamps arrive as UTC (invariant 6); the browser renders them in its locale, in local time or in UTC as the
// General settings say (09 §2).
import { tz } from './timezone.svelte';

/** Applies the General settings' time display ('local' or 'utc'). */
export function setTimeDisplay(v: 'local' | 'utc') {
	tz.zone = v === 'utc' ? 'UTC' : undefined;
}

/** The time zone every formatter uses: undefined is the browser's own. Reading it in a template tracks changes. */
export const timeZone = () => tz.zone;

export function time(iso: string | undefined): string {
	if (!iso) return '—';
	return new Date(iso).toLocaleTimeString(undefined, {
		hour: '2-digit',
		minute: '2-digit',
		timeZone: tz.zone,
		timeZoneName: tz.zone ? 'short' : undefined
	});
}

export function dateTime(iso: string | undefined): string {
	if (!iso) return '—';
	const d = new Date(iso);
	const zone = tz.zone;
	const day = (x: Date) => x.toLocaleDateString('en-CA', { timeZone: zone });
	return day(new Date()) === day(d)
		? time(iso)
		: d.toLocaleString(undefined, {
				month: 'short',
				day: 'numeric',
				hour: '2-digit',
				minute: '2-digit',
				timeZone: zone,
				timeZoneName: zone ? 'short' : undefined
			});
}

let flagsDrawn: boolean | undefined;

/** Whether this device draws flag emoji (bug 209): some Android phones show two boxed letters instead. A flag is one
 * glyph about as wide as one letter box; missing flags are two boxes side by side. Without a canvas (tests) flags stay. */
export function flagsWork(): boolean {
	if (flagsDrawn !== undefined) return flagsDrawn;
	flagsDrawn = true;
	try {
		const c = document.createElement('canvas').getContext('2d');
		if (!c) return flagsDrawn;
		c.font = '32px sans-serif';
		const flag = c.measureText('\u{1F1E9}\u{1F1EA}').width;
		const letter = c.measureText('\u{1F1E9}').width;
		if (flag > 0 && letter > 0) flagsDrawn = flag < letter * 1.5;
	} catch {
		// no canvas: keep the flags
	}
	return flagsDrawn;
}

/** A country's flag before its code (bug 120): "🇩🇪 DE", or the code alone where the device can't draw flags (bug
 * 209). Empty or unknown codes stay as they are. */
export function country(code: string | undefined): string {
	if (!code) return '—';
	const cc = code.toUpperCase();
	if (!/^[A-Z]{2}$/.test(cc) || !flagsWork()) return cc;
	return `${String.fromCodePoint(...[...cc].map((c) => 0x1f1e6 + c.charCodeAt(0) - 65))} ${cc}`;
}
