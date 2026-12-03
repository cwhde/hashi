// What the top bar search finds without asking the server (10b §2, bug 4): pages, the tabs of the top-level pages and
// every setting by its label. The server finds stored objects and their pages' tabs (/api/search).
// local.test.ts checks every tab and setting below against the page that shows it, so a renamed label breaks the test.

export type LocalHit = { title: string; detail: string; href: string; words?: string };
export type LocalGroup = { label: string; hits: LocalHit[] };

/** Every word of the query appears in the hit's text, case ignored (the server matches the same way). */
export function matches(q: string, text: string): boolean {
	const words = q.toLowerCase().split(/\s+/).filter(Boolean);
	const hay = text.toLowerCase();
	return words.length > 0 && words.every((w) => hay.includes(w));
}

/** The best hits first: title equal to the query, then starting with it, then the rest in their order. */
export function ranked<T extends { title: string }>(q: string, hits: T[]): T[] {
	const needle = q.trim().toLowerCase();
	const rank = (h: T) => {
		const t = h.title.toLowerCase();
		return t === needle ? 0 : t.startsWith(needle) ? 1 : 2;
	};
	return hits
		.map((h, i) => ({ h, i }))
		.sort((a, b) => rank(a.h) - rank(b.h) || a.i - b.i)
		.map((x) => x.h);
}

// Top-level pages with tabs. The first tab is the page itself; the others open with ?tab=.
export const pageTabs: { page: string; href: string; tabs: { value: string; label: string }[] }[] =
	[
		{
			page: 'Security',
			href: '/security',
			tabs: [{ value: 'counters', label: 'Counters' }]
		},
		{
			page: 'DNS',
			href: '/dns',
			tabs: [
				{ value: 'import', label: 'Import' },
				{ value: 'adguard', label: 'AdGuard rewrites' },
				{ value: 'agents', label: 'Agent DNS' }
			]
		},
		{
			page: 'Traefik',
			href: '/traefik',
			tabs: [
				{ value: 'middlewares', label: 'Middlewares' },
				{ value: 'certificates', label: 'Certificates' }
			]
		},
		{
			page: 'Activity',
			href: '/activity',
			tabs: [
				{ value: 'jobs', label: 'Jobs' },
				{ value: 'alerts', label: 'Alerts' },
				{ value: 'log', label: 'Live log' }
			]
		}
	];

// Settings by the label each shows (10c §1.2), with the words people may search for instead. `find` scrolls Settings to
// the label (lib/find.ts); `component` is the file that shows it, which the test reads.
export type SettingEntry = { label: string; category: string; component: string; words?: string };

export const settingCategories: Record<string, string> = {
	general: 'General',
	security: 'Security',
	edge: 'Edge protection',
	traefik: 'Services and Traefik',
	dns: 'DNS & agents',
	firewall: 'Firewall',
	pulse: 'Pulse',
	monitoring: 'Monitoring and notifications',
	public: 'Public pages',
	appearance: 'Appearance'
};

const general = 'settings/GeneralSettings';
const security = 'settings/SecuritySettings';
const vault = 'VaultPanel';
const sessions = 'settings/EdgeSessions';
const cap = 'security/ChallengeSettings';
const engine = 'security/EngineSummary';
const notify = 'status/Notifications';

export const settings: SettingEntry[] = [
	{ label: 'Root domain', category: 'general', component: general, words: 'domain' },
	{ label: 'Admin domain', category: 'general', component: general, words: 'hostname address' },
	{ label: 'Internal Hashi URL', category: 'general', component: general },
	{
		label: 'Reconcile interval (minutes)',
		category: 'general',
		component: general,
		words: 'sync interval'
	},
	{
		label: 'Show times in',
		category: 'general',
		component: general,
		words: 'timezone utc local time'
	},
	{ label: 'Passkeys', category: 'security', component: security, words: 'webauthn sign-in' },
	{ label: 'Active sessions', category: 'security', component: security, words: 'sign out' },
	{
		label: 'Idle timeout (minutes)',
		category: 'security',
		component: security,
		words: 'idle timeout session sign out inactivity'
	},
	{
		label: 'Allowed recovery CIDRs',
		category: 'security',
		component: security,
		words: 'recovery links'
	},
	{
		label: 'Trusted proxy CIDRs',
		category: 'security',
		component: security,
		words: 'trusted proxies x-forwarded-for'
	},
	{
		label: 'Vault',
		category: 'security',
		component: vault,
		words: 'secrets strict service mode master key'
	},
	{
		label: 'Request limit',
		category: 'edge',
		component: engine,
		words: 'rate abuse engine challenge'
	},
	{ label: 'Error responses', category: 'edge', component: engine, words: '4xx scanners trigger' },
	{ label: 'WAF matches', category: 'edge', component: engine, words: 'waf web firewall' },
	{ label: 'Challenge expiry', category: 'edge', component: engine },
	{ label: 'Max failed attempts', category: 'edge', component: engine, words: 'max failed ban' },
	{ label: 'CAPTCHA clearance', category: 'edge', component: engine, words: 'clearance pass' },
	{
		label: 'Counter decay',
		category: 'edge',
		component: engine,
		words: 'decay counters offence'
	},
	{
		label: 'Default WAF mode',
		category: 'edge',
		component: engine,
		words: 'waf mode web firewall'
	},
	{
		label: 'Connection limits',
		category: 'edge',
		component: engine,
		words: 'meters tcp new connections per minute open'
	},
	{ label: 'Blocklist refresh', category: 'edge', component: engine, words: 'feeds' },
	{ label: 'Ban escalation', category: 'edge', component: engine, words: 'bans grow length' },
	{ label: 'Enable CAPTCHA challenge', category: 'edge', component: cap, words: 'cap captcha' },
	{ label: 'Challenge domain', category: 'edge', component: cap, words: 'cap captcha page' },
	{ label: 'Cap dashboard service', category: 'edge', component: cap },
	{ label: 'Site key', category: 'edge', component: cap, words: 'cap' },
	{ label: 'Secret key', category: 'edge', component: cap, words: 'cap' },
	{
		label: 'Max session (hours)',
		category: 'edge',
		component: sessions,
		words: 'edge sign-in sso'
	},
	{
		label: 'Idle timeout (hours)',
		category: 'edge',
		component: sessions,
		words: 'edge sign-in idle'
	},
	{
		label: 'Remember device',
		category: 'edge',
		component: sessions,
		words: 'remember device edge sign-in stay signed in'
	},
	{
		label: 'Global middlewares',
		category: 'traefik',
		component: 'settings/TraefikSettings',
		words: 'traefik default'
	},
	{
		label: 'Enabled',
		category: 'dns',
		component: 'pulse/AgentDns',
		words: 'agent dns create names'
	},
	{ label: 'Internal domain', category: 'dns', component: 'pulse/AgentDns', words: 'agent dns' },
	{
		label: 'IP source',
		category: 'dns',
		component: 'pulse/AgentDns',
		words: 'agent dns address answer'
	},
	{
		label: 'Remove stale records after (hours)',
		category: 'dns',
		component: 'pulse/AgentDns',
		words: 'agent dns stale'
	},
	{
		label: 'Default NetBird mode',
		category: 'firewall',
		component: 'settings/FirewallSettings',
		words: 'netbird new host'
	},
	{
		label: 'TCP MSS clamping',
		category: 'firewall',
		component: 'settings/FirewallSettings',
		words: 'mss clamp packet size'
	},
	{
		label: 'Heartbeat interval (seconds)',
		category: 'pulse',
		component: 'pulse/PulseSettings',
		words: 'agent'
	},
	{
		label: 'Missed heartbeats before stale',
		category: 'pulse',
		component: 'pulse/PulseSettings',
		words: 'agent stale'
	},
	{
		label: 'Auto-update agents',
		category: 'pulse',
		component: 'pulse/PulseSettings',
		words: 'self-update'
	},
	{
		label: 'Healthy HTTP codes',
		category: 'monitoring',
		component: 'settings/MonitoringSettings',
		words: 'status check'
	},
	{
		label: 'Interval (seconds)',
		category: 'monitoring',
		component: 'settings/MonitoringSettings',
		words: 'interval check'
	},
	{
		label: 'Timeout (seconds)',
		category: 'monitoring',
		component: 'settings/MonitoringSettings',
		words: 'timeout'
	},
	{
		label: 'Degraded threshold (ms)',
		category: 'monitoring',
		component: 'settings/MonitoringSettings',
		words: 'degraded latency slow'
	},
	{
		label: 'History retention (days)',
		category: 'monitoring',
		component: 'settings/MonitoringSettings',
		words: 'retention'
	},
	{ label: 'Alert routing', category: 'monitoring', component: notify, words: 'notifications' },
	{
		label: 'Minimum severity',
		category: 'monitoring',
		component: notify,
		words: 'notifications alert'
	},
	{
		label: 'Recovery notifications',
		category: 'monitoring',
		component: notify,
		words: 'notifications recovery'
	},
	{
		label: 'Cooldown',
		category: 'monitoring',
		component: notify,
		words: 'cooldown notifications'
	},
	{
		label: 'Grouping window',
		category: 'monitoring',
		component: notify,
		words: 'notifications group alerts'
	},
	{
		label: 'Providers',
		category: 'monitoring',
		component: notify,
		words: 'telegram email smtp notifications'
	},
	{ label: 'App dashboard', category: 'public', component: 'settings/PublicPages' },
	{ label: 'Status page', category: 'public', component: 'settings/PublicPages' },
	{
		label: 'Default sort',
		category: 'public',
		component: 'settings/PublicPages',
		words: 'order sort dashboard'
	},
	{
		label: 'Show new services by default',
		category: 'public',
		component: 'settings/PublicPages'
	},
	{
		label: 'Theme',
		category: 'appearance',
		component: 'settings/AppearanceSettings',
		words: 'colours colors dark light'
	},
	{ label: 'Overview widgets', category: 'appearance', component: 'settings/AppearanceSettings' },
	{ label: 'Reduce transparency', category: 'appearance', component: 'settings/AppearanceSettings' }
];

export const settingHref = (s: SettingEntry) =>
	`/settings?category=${s.category}&find=${encodeURIComponent(s.label)}`;

/** The local groups that match q: pages from the navigation, tabs, settings. */
export function localSearch(q: string, pages: { label: string; href: string }[]): LocalGroup[] {
	const pick = (hits: LocalHit[]) =>
		ranked(
			q,
			hits.filter((h) => matches(q, `${h.title} ${h.detail} ${h.words ?? ''}`))
		).slice(0, 8);
	const groups: LocalGroup[] = [
		{
			label: 'Pages',
			hits: pick(pages.map((p) => ({ title: p.label, detail: 'Page', href: p.href })))
		},
		{
			label: 'Tabs',
			hits: pick(
				pageTabs.flatMap((p) =>
					p.tabs.map((t) => ({
						title: t.label,
						detail: p.page,
						href: `${p.href}?tab=${t.value}`
					}))
				)
			)
		},
		{
			label: 'Settings',
			hits: pick([
				...Object.entries(settingCategories).map(([id, label]) => ({
					title: label,
					detail: 'Settings',
					href: `/settings?category=${id}`
				})),
				...settings.map((s) => ({
					title: s.label,
					detail: `Settings · ${settingCategories[s.category]}`,
					href: settingHref(s),
					words: s.words
				}))
			])
		}
	];
	return groups.filter((g) => g.hits.length > 0);
}
