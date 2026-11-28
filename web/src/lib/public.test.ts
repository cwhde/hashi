import { expect, test } from 'vitest';
import {
	dayDetail,
	dayName,
	hourDetail,
	duration,
	minuteDetail,
	minuteHealth,
	minuteUptime,
	sinceTile,
	stateWord,
	stripText,
	when,
	worst,
	downtimeRow,
	type Day
} from './public.ts';

const at = (hhmm: string) => {
	const [h, m] = hhmm.split(':').map(Number);
	return new Date(2026, 10, 20, h, m).toISOString();
};

test('duration', () => {
	expect(duration(10_000)).toBe('1 min');
	expect(duration(31 * 60_000)).toBe('31 min');
	expect(duration(125 * 60_000)).toBe('2 h 5 min');
	expect(duration(14 * 3_600_000)).toBe('14 h');
	expect(duration(76 * 3_600_000)).toBe('3 d 4 h');
});

test('day names are Hashi’s dates as given', () => {
	expect(dayName('2026-11-21', false)).toBe('Sat 21 Nov');
	expect(dayName('2026-11-22', true)).toBe('Today');
});

// 07 §7.1: a bar names its downtime with times and length; a degraded day says degraded; a day without data says so.
test('day details', () => {
	const day = (d: Partial<Day>): Day => ({ date: '2026-11-20', state: 'up', spells: [], ...d });
	expect(dayDetail(day({ uptime: 100 }), false)).toEqual({
		when: 'Fri 20 Nov',
		text: 'No downtime',
		extra: 'Uptime 100%'
	});
	expect(
		dayDetail(
			day({
				state: 'down',
				uptime: 99.93,
				spells: [
					{ state: 'degraded', start: at('10:00'), end: at('10:20') },
					{ state: 'down', start: at('19:55'), end: at('19:56') }
				]
			}),
			false
		)
	).toEqual({ when: 'Fri 20 Nov', text: 'Down 19:55–19:56 (1 min)', extra: 'Uptime 99.93%' });
	expect(
		dayDetail(
			day({
				state: 'degraded',
				spells: [{ state: 'degraded', start: at('14:10'), end: at('14:30') }]
			}),
			false
		).text
	).toBe('Degraded 14:10–14:30 (20 min)');
	expect(
		dayDetail(
			day({ state: 'down', spells: [{ state: 'down', start: at('13:36') }] }),
			true,
			Date.parse(at('13:42'))
		)
	).toEqual({ when: 'Today', text: 'Down since 13:36', extra: '6 min so far' });
	// An outage that began days ago names its start day, or it reads as this morning (bug 180).
	expect(
		dayDetail(
			day({ state: 'down', spells: [{ state: 'down', start: at('09:23') }] }),
			true,
			Date.parse(at('09:23')) + (3 * 24 + 11) * 3600_000
		)
	).toEqual({ when: 'Today', text: 'Down since 20 Nov, 09:23', extra: '3 d 11 h so far' });
	expect(downtimeRow({ state: 'down', start: at('09:23'), end: at('09:50') }).end).toBe('09:50');
	expect(
		downtimeRow({
			state: 'down',
			start: at('23:50'),
			end: new Date(Date.parse(at('23:50')) + 20 * 60_000).toISOString()
		}).end
	).toBe('21 Nov, 00:10');
	expect(dayDetail(day({ uptime: 98.96 }), false)).toEqual({
		when: 'Fri 20 Nov',
		text: 'Some checks failed',
		extra: 'Uptime 98.96%'
	});
	expect(dayDetail(day({ state: 'unknown' }), false)).toEqual({
		when: 'Fri 20 Nov',
		text: 'No data'
	});
});

test('the last hour pads on the left and names each round', () => {
	const minutes = [
		{ at: at('13:40'), state: 'up' as const, latency_ms: 42 },
		{ at: at('13:41'), state: 'down' as const, latency_ms: 0 }
	];
	const h = minuteHealth(minutes);
	expect(h.length).toBe(60);
	expect(h.slice(-3)).toEqual(['unknown', 'up', 'down']);
	expect(minuteDetail(minutes, 58)).toEqual({ when: '13:40', text: 'Up', extra: '42 ms' });
	expect(minuteDetail(minutes, 59)).toEqual({ when: 'Now', text: 'Down' });
	expect(minuteDetail(minutes, 3).text).toBe('No data');
});

test('since and worst', () => {
	expect(['up', 'degraded', 'down', 'paused', 'unknown'].map(stateWord)).toEqual([
		'Up',
		'Degraded',
		'Down',
		'',
		'No data'
	]);
	const now = Date.parse(at('13:42'));
	expect(sinceTile('down', at('13:36'), now)).toEqual(['Down for', '6 min']);
	expect(sinceTile('degraded', at('13:30'), now)).toEqual(['Degraded for', '12 min']);
	expect(sinceTile('up', at('00:01'), now)).toEqual(['Up for', '13 h 41 min']);
	expect(sinceTile('unknown', at('13:30'), now)).toEqual(['State', 'No data']);
	expect(worst(['up', 'degraded', 'up'])).toBe('degraded');
	expect(worst(['up', 'down', 'degraded'])).toBe('down');
	expect(worst([])).toBe('unknown');
});

test('a strip tells a screen reader what it holds, in the words the page uses', () => {
	expect(stripText(['unknown', 'up', 'up'], 'day')).toBe('2 days, all up');
	expect(stripText(['up', 'down', 'degraded', 'degraded'], 'day')).toBe(
		'4 days: 1 down, 2 degraded'
	);
	expect(stripText(['unknown', 'down'], 'check')).toBe('1 check: 1 down');
	expect(stripText(['unknown', 'unknown'], 'day')).toBe('No data');
});

test('a time on a public page reads the same everywhere: 24 hours, a date when not today', () => {
	const iso = new Date(2026, 10, 20, 9, 5).toISOString();
	expect(when(iso, new Date(2026, 10, 20, 18, 0).getTime())).toBe('09:05');
	expect(when(iso, new Date(2026, 10, 22, 8, 0).getTime())).toBe('20 Nov, 09:05');
});

test('the Last hour view states the hour’s uptime, not the day’s (bug 165)', () => {
	const at = (i: number) => new Date(Date.UTC(2026, 10, 22, 18, i)).toISOString();
	const m = (i: number, state: 'up' | 'degraded' | 'down') => ({ at: at(i), state, latency_ms: 5 });
	expect(minuteUptime([m(0, 'down'), m(1, 'down')])).toBe(0);
	expect(minuteUptime([m(0, 'up'), m(1, 'degraded'), m(2, 'down'), m(3, 'up')])).toBe(75); // degraded still answered
	expect(minuteUptime([])).toBeUndefined();
	// Only the bars shown: the last 60.
	expect(
		minuteUptime([
			...Array.from({ length: 10 }, (_, i) => m(i, 'down')),
			...Array.from({ length: 60 }, (_, i) => m(i, 'up'))
		])
	).toBe(100);
});

test('an hour of the last day names its span, or "This hour", then says what happened (bug 201)', () => {
	const at = new Date(2026, 10, 22, 14, 0).toISOString();
	const now = new Date(2026, 10, 22, 16, 30).getTime();
	expect(hourDetail({ at, state: 'up', uptime: 100, spells: [] }, false, now)).toEqual({
		when: '14:00–15:00',
		text: 'No downtime',
		extra: 'Uptime 100%'
	});
	expect(hourDetail({ at, state: 'unknown', spells: [] }, true, now)).toEqual({
		when: 'This hour',
		text: 'No data'
	});
	const down = {
		state: 'down' as const,
		start: new Date(2026, 10, 22, 14, 10).toISOString(),
		end: new Date(2026, 10, 22, 14, 12).toISOString()
	};
	expect(hourDetail({ at, state: 'down', uptime: 96, spells: [down] }, false, now).text).toBe(
		'Down 14:10–14:12 (2 min)'
	);
});
