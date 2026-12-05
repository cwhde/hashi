import { expect, test } from '@playwright/test';
import {
	attachFailureDump,
	cloneSeededHashi,
	createBehindRouterHost,
	createHttpService,
	signInSeeded
} from './harness';

attachFailureDump();

test('Rule sets, WAF, User middlewares, Traffic, Security engine, Scripts, and Global search', async ({
	page
}) => {
	const { inst, seed } = await cloneSeededHashi('security-scripts');
	try {
		await signInSeeded(page, inst, seed);

		// Create `home` IP set (192.0.2.44) and `home-a` behind-router host so this spec is 100% standalone.
		await page.goto(`${inst.baseURL}/ip-sets`);
		await page.getByRole('button', { name: 'Add set' }).click();
		await page.getByLabel('Name', { exact: true }).fill('home');
		await page.getByLabel('IP address').fill('192.0.2.44');
		await page.getByRole('button', { name: 'Create set' }).click();
		await expect(page.getByRole('heading', { name: 'home' })).toBeVisible();
		await createBehindRouterHost(page, inst.baseURL, 'home-a');

		// Rule sets (06 §13) + Guarded service + trace.
		await page.goto(`${inst.baseURL}/rule-sets`);
		await page.getByRole('button', { name: 'Add rule set' }).click();
		await page.getByLabel('Slug').fill('e2e-shared');
		await page.getByRole('button', { name: 'Add rule set' }).last().click();
		await expect(page).toHaveURL(/\/rule-sets\/[0-9A-Z]+$/);
		await page.getByRole('button', { name: 'Add rule', exact: true }).click();
		await page.getByRole('combobox', { name: 'Path match' }).click();
		await page.getByRole('option', { name: 'prefix' }).click();
		await page.locator('#pp').fill('/admin');
		await expect(page.getByRole('radio', { name: /Pass CAPTCHA/ })).toBeVisible(); // bug 61
		await page.getByRole('radio', { name: /Deny/ }).click();
		await page.getByRole('button', { name: 'Save rule' }).click();
		await expect(page.getByText('/admin')).toBeVisible();
		await createHttpService(page, inst.baseURL, {
			name: 'Guarded',
			domain: 'guarded',
			address: '192.0.2.21',
			port: '8080'
		});
		await page.getByRole('link', { name: /^Guarded/ }).click();
		await page.getByRole('tab', { name: 'Access' }).click();
		await page.getByRole('button', { name: 'Attach rule set' }).click();
		await page.getByRole('combobox').last().click();
		await page.getByRole('option', { name: 'e2e-shared' }).click();
		await page.getByRole('button', { name: 'Attach', exact: true }).click();
		await expect(page.getByRole('link', { name: 'e2e-shared' })).toBeVisible();
		await page.getByLabel('Address to try').fill('203.0.113.7');
		await page.getByLabel('Path to try').fill('/admin/x');
		await page.getByRole('button', { name: 'Test request' }).click();
		await expect(page.getByLabel('Decides')).toBeVisible();

		// S10 WAF tab (bugs 18, 65).
		await page.getByRole('tab', { name: 'WAF' }).click();
		await expect(page.getByText('Mode per path')).toBeVisible();
		await expect(page.getByLabel('WAF mode for the whole service')).toContainText(
			'default (headers only)'
		);
		await page.getByRole('button', { name: 'Add path' }).click();
		await page.getByLabel('Path', { exact: true }).fill('/upload');
		await expect(page.getByText('No exclusions')).toBeVisible();
		await page.getByRole('button', { name: 'Add rule' }).click();
		await page.getByLabel('Search rules').fill('SQL Injection Attack Detected via libinjection');
		await page
			.getByRole('option', { name: /SQL Injection Attack Detected via libinjection 942100$/ })
			.click();
		await page.getByRole('button', { name: 'Add rule' }).click();
		await page.getByLabel('Search rules').fill('920440');
		await page.getByRole('option', { name: /URL file extension is restricted by policy/ }).click();
		await expect(page.getByRole('button', { name: 'Save WAF' })).toHaveCount(0);
		await page.getByRole('button', { name: 'Save and publish' }).click();
		await expect(page.getByRole('status')).toContainText('Saved');
		await expect(page.getByRole('button', { name: 'Save and publish' })).toBeDisabled();
		await page.reload();
		await page.getByRole('tab', { name: 'WAF' }).click();
		await expect(page.getByLabel('Path', { exact: true })).toHaveValue('/upload');
		await expect(page.getByText('942100 · SQL injection')).toBeVisible();
		await expect(page.getByText('920440 · Protocol enforcement')).toBeVisible();
		await page.setViewportSize({ width: 390, height: 844 });
		await page.screenshot({ path: 'test-results/s10-waf-phone.png', fullPage: true });
		await page.setViewportSize({ width: 1280, height: 800 });

		// Bug 25: user middleware file + global middleware setting + error recovery.
		const guardedURL = page.url();
		await page.goto(`${inst.baseURL}/traefik?tab=middlewares`);
		const editor = page.getByRole('textbox', { name: 'User middleware file' });
		await editor.click();
		await page.keyboard.insertText('http:\n  routers: {}\n');
		await expect(page.getByText(/Line 2: under http: only middlewares/)).toBeVisible();
		await expect(page.getByRole('button', { name: 'Save', exact: true })).toBeDisabled();
		await page.keyboard.press('ControlOrMeta+a');
		await page.keyboard.insertText(
			'# office and frames\nhttp:\n  middlewares:\n    office-only:\n      ipAllowList:\n        sourceRange: [192.0.2.0/24]\n' +
				'    no-frames:\n      headers:\n        customResponseHeaders:\n          X-Frame-Options: DENY\n'
		);
		await expect(page.getByText('2 middlewares')).toBeVisible();
		await expect(page.getByText('Valid (unsaved)')).toBeVisible();
		await page.getByRole('button', { name: 'Save', exact: true }).click();
		await expect(page.getByRole('status').first()).toContainText('Saved');
		await expect(page.getByText('Valid', { exact: true })).toBeVisible();
		await page.goto(`${inst.baseURL}/settings?category=traefik`);
		await page.getByRole('switch', { name: 'Use no-frames on every service' }).click();
		await page.getByRole('button', { name: 'Save', exact: true }).click();
		await expect(page.getByRole('status')).toContainText('Saved');
		await page.goto(`${inst.baseURL}/traefik?tab=middlewares`);
		await expect(page.getByText('Valid', { exact: true })).toBeVisible();
		await editor.click();
		await page.keyboard.press('ControlOrMeta+End');
		await page.keyboard.insertText('bad');
		await expect(page.getByText(/^Line \d+:/)).toBeVisible();
		for (let i = 0; i < 3; i++) await page.keyboard.press('Backspace');
		await expect(page.getByText('Valid', { exact: true })).toBeVisible();
		await expect(page.getByRole('list', { name: 'Middlewares in the file' })).toContainText(
			'global'
		);
		await page.setViewportSize({ width: 390, height: 844 });
		await page.screenshot({ path: 'test-results/bug25-middlewares-phone.png', fullPage: true });
		await page.setViewportSize({ width: 1280, height: 800 });

		// Traffic options (04 §1.1a) on Guarded.
		await page.goto(guardedURL);
		await expect(page.getByRole('tab', { name: 'Monitoring' })).toHaveCount(0); // bug 61
		await expect(page.getByText('Checks', { exact: true })).toBeVisible();
		await page.getByRole('tab', { name: 'Traffic' }).click();
		await page.getByRole('radio', { name: /^Custom/ }).click();
		await page.getByLabel('Custom host').fill('guarded.internal.example');
		await page.getByRole('switch', { name: /X-Real-IP/ }).click();
		await page.getByRole('button', { name: 'Add header' }).first().click();
		await page.getByLabel('Header name').first().fill('X-Extra');
		await page.getByLabel('Header value').first().fill('one');
		await page.getByLabel('Response timeout (s)').fill('120');
		await page
			.getByRole('list', { name: 'Extra middlewares' })
			.getByRole('button', { name: 'office-only' })
			.click();
		await page.getByRole('button', { name: 'Save and publish' }).click();
		await expect(page.getByRole('status').first()).toContainText('Saved');
		await page.setViewportSize({ width: 390, height: 844 });
		await page.screenshot({ path: 'test-results/bug25-traffic-phone.png', fullPage: true });
		expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(
			390
		);
		await page.setViewportSize({ width: 1280, height: 800 });
		await page.getByRole('tab', { name: 'Rendered config' }).click();
		for (const want of [
			'Host: guarded.internal.example',
			'X-Real-Ip: ""',
			'X-Extra: one',
			'responseHeaderTimeout: 120s',
			'- office-only',
			'- no-frames'
		]) {
			await expect(page.locator('pre')).toContainText(want);
		}
		await page.goto(`${inst.baseURL}/traefik?tab=middlewares`);
		await expect(page.getByRole('list', { name: 'Middlewares in the file' })).toContainText(
			'used by Guarded'
		);

		// Security dashboard, manual bans, Counters, Activity audit, Address page (bug 135), dynamic challenge.
		await page.goto(`${inst.baseURL}/security`);
		await expect(page.getByText('Top denied addresses')).toBeVisible();
		await expect(page.getByText('WAF matches', { exact: true }).first()).toBeVisible();
		await page.getByRole('radio', { name: '7d' }).click();
		await expect(page.getByText('Kernel meters')).toBeVisible();
		await page.setViewportSize({ width: 390, height: 844 });
		expect(
			await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
			'the dashboard is wider than a phone'
		).toBe(true);
		await page.screenshot({ path: 'test-results/s10-dashboard-phone.png', fullPage: true });
		await page.setViewportSize({ width: 1280, height: 800 });
		await page.goto(`${inst.baseURL}/ip-sets/sys-dynamic-blocked`);
		await page.getByLabel('Address', { exact: true }).fill('198.51.100.77');
		await page.getByLabel('Minutes').fill('10');
		await page.getByRole('button', { name: 'Ban', exact: true }).click();
		await expect(page.getByText('1 banned address')).toBeVisible();
		await page.goto(`${inst.baseURL}/security`);
		await page.getByRole('tab', { name: 'Counters' }).click();
		await expect(page.getByRole('row', { name: /198\.51\.100\.77/ })).toContainText('banned');
		await page.getByLabel('Select 198.51.100.77').check();
		await expect(page.getByRole('button', { name: 'Reset 1 counters' })).toBeVisible();
		await page.getByLabel('Search counters').fill('not-an-address'); // bug 81
		await expect(page.getByText('q must be an address or a CIDR')).toBeVisible();
		await expect(page.getByRole('row', { name: /198\.51\.100\.77/ })).toHaveCount(0);
		await expect(page.getByRole('button', { name: /Reset \d+ counters/ })).toHaveCount(0);
		await page.getByLabel('Search counters').fill('');
		await expect(page.getByRole('row', { name: /198\.51\.100\.77/ })).toContainText('banned');
		await expect(page.getByText('counters decay by 1 per quiet period.')).toHaveCount(0); // bug 93
		await page.getByRole('button', { name: 'About counters' }).click();
		await expect(page.getByText('counters decay by 1 per quiet period.')).toBeVisible();
		await page.keyboard.press('Escape');
		await page.getByRole('button', { name: 'Actions for 198.51.100.77' }).click();
		await page.getByRole('menuitem', { name: 'Unban' }).click();
		await expect(page.getByRole('row', { name: /198\.51\.100\.77/ })).not.toContainText('banned');
		await page.setViewportSize({ width: 390, height: 844 });
		await expect(page.getByRole('button', { name: 'Actions for 198.51.100.77' })).toBeInViewport();
		await page.screenshot({ path: 'test-results/s10-counters-phone.png', fullPage: true });
		await page.setViewportSize({ width: 1280, height: 800 });
		await page.getByRole('button', { name: 'Actions for 198.51.100.77' }).click();
		await page.getByRole('menuitem', { name: 'Edit counters' }).click();
		await page.getByLabel('Ban counter').fill('4');
		await page.getByRole('dialog').getByRole('button', { name: 'Save', exact: true }).click();
		await expect(page.getByRole('row', { name: /198\.51\.100\.77/ })).toContainText('4');
		await page.goto(`${inst.baseURL}/activity`);
		await expect(page.getByRole('row', { name: /Security counters edited/ }).first()).toContainText(
			'ban 1 → 4'
		);
		await page.getByRole('button', { name: 'Account', exact: true }).first().click();
		await page.getByRole('menuitem', { name: 'Sign out' }).click();
		await page.getByRole('button', { name: 'Sign in with a passkey' }).click();
		await expect(page).toHaveURL(/\/overview$/);
		await page.goto(`${inst.baseURL}/ip-sets/address?ip=198.51.100.77`);
		const engine = page.locator('section', {
			has: page.getByRole('heading', { name: 'Abuse engine' })
		});
		await expect(engine).toContainText('No active action');
		await expect(
			engine.getByText('Ban counter').locator('xpath=following-sibling::dd[1]')
		).toContainText('4');
		await expect(page.getByRole('list', { name: 'Recent events' })).toContainText('Banned');
		await page.getByRole('button', { name: 'Challenge', exact: true }).click();
		await expect(page.getByRole('status')).toContainText('challenged');
		await expect(engine).toContainText('challenged');
		await page.getByRole('button', { name: 'Clear challenge' }).click();
		await expect(page.getByRole('status')).toContainText('Challenge ended');
		await expect(engine).toContainText('No active action');
		await page.goto(`${inst.baseURL}/ip-sets/sys-dynamic-challenge`);
		await expect(page.getByText('No entries', { exact: true })).toBeVisible();
		await page.getByLabel('Address', { exact: true }).fill('198.51.100.78');
		await page.getByLabel('Minutes').fill('10');
		await page.getByRole('button', { name: 'Challenge', exact: true }).click();
		await expect(page.getByText('1 challenged address')).toBeVisible();
		await page.setViewportSize({ width: 390, height: 844 });
		await expect(page.getByRole('button', { name: 'Actions for 198.51.100.78' })).toBeInViewport();
		await page.screenshot({ path: 'test-results/s10-dynamic-phone.png', fullPage: true });
		await page.setViewportSize({ width: 1280, height: 800 });
		await page.getByRole('button', { name: 'Actions for 198.51.100.78' }).click();
		await page.getByRole('menuitem', { name: 'End challenge' }).click();
		await expect(page.getByText('No entries', { exact: true })).toBeVisible();

		// S11 scripts (09 §1) + Bug 213/219 behind-router SSH login + subnets.
		await page.goto(`${inst.baseURL}/scripts`);
		await expect(page.getByText('No scripts yet.')).toBeVisible();
		await page.getByRole('button', { name: 'New script' }).click();
		await page.getByLabel('Name', { exact: true }).fill('Disk report');
		await page.getByLabel('Schedule (cron)').fill('30 3 * * 0');
		await expect(page.getByText(/^Next runs \(host time\): Sun, [^,]+, 03:30/)).toBeVisible(); // bug 85
		await page.getByRole('button', { name: 'Add variable' }).click();
		await page.getByLabel('Variable name').fill('KEEP');
		await page.getByLabel('Value of KEEP').fill('14');
		await page.getByRole('button', { name: 'Save' }).click();
		await expect(page.getByRole('status')).toContainText('Saved · pending');
		await expect(page.getByLabel('Changes to the file').last()).toContainText('set -eu');
		await page.setViewportSize({ width: 390, height: 844 });
		expect(
			await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
			'the scripts page is wider than a phone'
		).toBe(true);
		await page.screenshot({ path: 'test-results/s11-scripts-plan-phone.png', fullPage: true });
		await page.setViewportSize({ width: 1280, height: 800 });
		await page.getByRole('button', { name: 'Approve and apply' }).first().click();
		await expect(page.getByRole('status')).toContainText('Applied');
		await page.getByRole('button', { name: 'Run now' }).click();
		await expect(page.getByLabel('Output')).toContainText('fake run of disk-report');
		await expect(page.getByRole('button', { name: /succeeded/ })).toBeVisible();
		await expect(page.getByText(/^Next runs \(host time\): Sun/)).toBeVisible();
		await page.screenshot({ path: 'test-results/s11-scripts.png', fullPage: true });
		await page.goto(`${inst.baseURL}/connections`);
		await page.getByRole('button', { name: 'Actions for home-a' }).click();
		await page.getByRole('menuitem', { name: 'Edit' }).click();
		await page.getByRole('button', { name: 'Add SSH login' }).click();
		await page.getByLabel('SSH address').fill('198.18.3.9');
		await page.getByRole('radio', { name: 'Manual setup' }).check();
		await page.getByRole('button', { name: 'Scan host key' }).click();
		await page.getByRole('button', { name: 'Trust & pin key' }).click();
		await expect(page.getByText('root@198.18.3.9:22 · Behind NAT')).toBeVisible();
		const homeA = async () =>
			(
				(await (await page.request.get(`${inst.baseURL}/api/firewall/hosts`)).json()).hosts as {
					name: string;
					host: string;
					id: string;
				}[]
			).find((h) => h.name === 'home-a')!;
		const impact = await (
			await page.request.get(
				`${inst.baseURL}/api/firewall/hosts/${(await homeA()).id}/script-impact`
			)
		).json();
		expect(impact.scripts).toEqual([
			expect.objectContaining({ name: 'Disk report', effect: 'stops' })
		]);
		await page.getByRole('button', { name: 'Actions for home-a' }).click();
		await page.getByRole('menuitem', { name: 'Edit' }).click();
		await page.getByRole('button', { name: 'Remove SSH login' }).click();
		const off = page.getByRole('alertdialog');
		await expect(off).toContainText('Remove SSH login for home-a?');
		await expect(off.getByRole('list', { name: 'Scripts' })).toContainText(
			'Disk reportstops on this host'
		);
		await page.screenshot({ path: 'test-results/bug213-remove-login.png' });
		await off.getByRole('button', { name: 'Remove login' }).click();
		await expect(off).toHaveCount(0);
		await expect(page.getByText('root@198.18.3.9:22 · Behind NAT')).toHaveCount(0);
		expect((await homeA()).host).toBe('');
		await page.goto(`${inst.baseURL}/firewall/${(await homeA()).id}`);
		await page.getByLabel('Subnets', { exact: true }).fill('10.33.0.0/22');
		await page.getByRole('button', { name: 'Save', exact: true }).first().click();
		await expect
			.poll(async () => ((await homeA()) as unknown as { subnets: string[] }).subnets)
			.toEqual(['10.33.0.0/22']);

		// Edge protection settings (bugs 26, 36), sign-in providers, blocklists.
		await page.goto(`${inst.baseURL}/security`);
		await page.getByRole('link', { name: 'Edge protection settings' }).click();
		await expect(page).toHaveURL(/category=edge/);
		await expect(page.getByText('Cap challenge')).toBeVisible();
		await expect(page.getByLabel('Challenge domain')).toHaveValue(/^captcha\.hashi\./);
		await page.setViewportSize({ width: 390, height: 844 });
		const fits = await page.evaluate(
			() => document.documentElement.scrollWidth <= window.innerWidth
		);
		expect(fits, 'the page is wider than a phone').toBe(true);
		await page.screenshot({ path: 'test-results/s10-challenge-phone.png', fullPage: true });
		await page.setViewportSize({ width: 1280, height: 800 });
		await expect(page.getByText('1600 requests in 10 s')).toBeVisible();
		await expect(page.getByText('40 in 10 s', { exact: true })).toBeVisible();
		await expect(page.getByText('600/min, 1000 concurrent')).toBeVisible();
		await page.getByRole('button', { name: 'Edit' }).click();
		await page.getByLabel('New connections (per min)').fill('700');
		await page.getByRole('dialog').getByRole('button', { name: 'Save', exact: true }).click();
		await expect(page.getByText('700/min, 1000 concurrent')).toBeVisible();
		await page.goto(`${inst.baseURL}/connections`);
		await expect(page.getByText('No sign-in providers')).toBeVisible();
		await page.goto(`${inst.baseURL}/ip-sets`);
		await page.getByRole('button', { name: 'Add blocklist' }).click();
		await expect(page.getByText('Spamhaus DROP', { exact: true })).toBeVisible();
		await page.setViewportSize({ width: 390, height: 844 });
		await page.screenshot({ path: 'test-results/s10-blocklists-phone.png' });
		await page.setViewportSize({ width: 1280, height: 800 });
		await page.keyboard.press('Escape');

		// Bug 41: open tab in URL survives reload.
		await page.goto(`${inst.baseURL}/security`);
		await page.getByRole('tab', { name: 'Counters' }).click();
		await expect(page).toHaveURL(/[?&]tab=counters/);
		await page.reload();
		await expect(page.getByRole('tab', { name: 'Counters' })).toHaveAttribute(
			'aria-selected',
			'true'
		);

		// Bugs 91 & 40: unsaved Settings draft survives category switches and leave guard.
		await page.goto(`${inst.baseURL}/settings?category=pulse`);
		const heartbeat = page.getByLabel('Heartbeat interval (seconds)');
		const before = await heartbeat.inputValue();
		await heartbeat.fill(String(Number(before) + 7));
		const cats = page.getByRole('navigation', { name: 'Settings categories' });
		await cats.getByRole('button', { name: 'General' }).click();
		await cats.getByRole('button', { name: 'Pulse' }).click();
		await expect(heartbeat).toHaveValue(String(Number(before) + 7));
		page.once('dialog', (d) => void d.dismiss());
		await page.getByRole('link', { name: 'Services' }).first().click();
		await expect(page).toHaveURL(/\/settings/);
		await expect(heartbeat).toHaveValue(String(Number(before) + 7));
		await heartbeat.fill(before);

		// Bug 4: keyboard-only global search.
		const search = async (q: string, top: string | RegExp) => {
			await page.keyboard.press('ControlOrMeta+k');
			const box = page.getByRole('dialog').getByLabel('Search Hashi');
			await expect(box).toBeFocused();
			await page.keyboard.type(q);
			await expect(page.getByRole('option', { selected: true })).toContainText(top);
			await page.keyboard.press('Enter');
		};
		await page.goto(`${inst.baseURL}/overview`);
		await expect(page.getByRole('heading', { name: 'Overview', level: 1 })).toBeVisible();
		await search('192.0.2.44', 'Look up 192.0.2.44');
		await expect(page).toHaveURL(/\/ip-sets\/address\?ip=192\.0\.2\.44$/);
		await expect(page.getByRole('heading', { name: '192.0.2.44' })).toBeVisible();
		await page.keyboard.press('ControlOrMeta+k');
		await expect(page.getByRole('dialog').getByLabel('Search Hashi')).toBeFocused();
		await page.keyboard.type('192.0.2.44');
		await expect(page.getByRole('option', { name: /192\.0\.2\.44\s*in home/ })).toBeVisible();
		await page.screenshot({ path: 'test-results/visual/search-address.png' });
		await page.keyboard.press('Escape');
		await search('guarded waf', 'Guarded · WAF');
		await expect(page).toHaveURL(/\/services\/[0-9A-Z]+\?tab=waf$/);
		await expect(page.getByRole('tab', { name: 'WAF' })).toHaveAttribute('aria-selected', 'true');
		await search('request limit', 'Request limit');
		await expect(page).toHaveURL(/category=edge&find=Request%20limit$/);
		await expect(page.getByText('Request limit', { exact: true })).toHaveClass(/ring-2/);
		await search('counters', 'Counters');
		await expect(page).toHaveURL(/\/security\?tab=counters$/);
		await expect(page.getByRole('tab', { name: 'Counters' })).toHaveAttribute(
			'aria-selected',
			'true'
		);
	} finally {
		await inst.stop();
	}
});
