// Plain names for the abuse engine's sources and event types (06 §3, §6.1), shared by the Security tabs.
const sources: Record<string, string> = {
	l7_rate: 'Request limit',
	l7_waf: 'WAF',
	l7_errors: 'Error responses',
	l7_challenge_failed: 'Failed challenge',
	l4_meter: 'Kernel meter',
	manual: 'Manual'
};

export const sourceLabel = (s: string) => sources[s] ?? (s || '—');

const events: Record<string, string> = {
	challenge_entered: 'Challenged',
	challenge_solved: 'Challenge solved',
	challenge_skipped_allowed: 'Challenge skipped (allowlisted)',
	ban_created: 'Banned',
	ban_applied: 'Ban applied',
	ban_apply_failed: 'Ban apply failed',
	ban_removed_host: 'Ban removed',
	ban_expired: 'Ban expired',
	challenge_expired: 'Challenge expired',
	ban_skipped_allowed: 'Ban skipped (allowlisted)',
	waf_match: 'WAF blocked',
	dynamic_removed: 'Manually removed',
	counters_edited: 'Counters edited',
	counters_reset: 'Counters reset'
};

export const eventLabel = (t: string) => events[t] ?? t;
