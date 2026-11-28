import { describe, expect, it } from 'vitest';
import { banSteps, span } from './bans.ts';

// Bug 203: the Ban length bars followed the step number (1/12, 2/12, …), not the length, and kept growing past the cap.
const prod = {
	ban_function: 'exponential',
	ban_base_seconds: 1800,
	ban_k: 3,
	ban_max_seconds: 30 * 86400,
	ban_permanent_after: 0
} as const;

describe('banSteps', () => {
	it('draws each bar at its true share of the longest ban, so the capped rows are equal', () => {
		const s = banSteps(prod);
		expect(s.map((x) => x.text)).toEqual([
			'30 min',
			'90 min',
			'4 h 30 min',
			'13 h 30 min',
			'1 d 17 h',
			'5 d 2 h',
			'15 d 5 h',
			'30 d',
			'30 d',
			'30 d',
			'30 d',
			'30 d'
		]);
		expect(s[0]!.share).toBeCloseTo(1800 / (30 * 86400));
		expect(s[6]!.share).toBeCloseTo((1800 * 3 ** 6) / (30 * 86400));
		expect(s.slice(7).every((x) => x.share === 1)).toBe(true);
	});
	it('ends with a full permanent row', () => {
		const s = banSteps({ ...prod, ban_permanent_after: 3 });
		expect(s.map((x) => x.text)).toEqual(['30 min', '90 min', 'permanent']);
		expect(s[2]!.share).toBe(1);
	});
	it('gives every row the same bar when the length never changes', () => {
		const s = banSteps({ ...prod, ban_function: 'constant', ban_max_seconds: 86400 });
		expect(new Set(s.map((x) => x.share)).size).toBe(1);
		expect(s[0]!.share).toBeCloseTo(1800 / 86400);
	});
});

describe('span', () => {
	it('uses hours and minutes between 2 hours and a day', () => {
		expect(span(90 * 60)).toBe('90 min');
		expect(span(3600)).toBe('1 h');
		expect(span(2 * 3600)).toBe('2 h');
		expect(span(4.5 * 3600)).toBe('4 h 30 min');
		expect(span(86400 + 23.8 * 3600)).toBe('2 d');
		expect(span(45)).toBe('45 s');
	});
});
