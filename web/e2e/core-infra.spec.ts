import { expect, test } from '@playwright/test';
import {
	attachFailureDump,
	cloneSeededHashi,
	createBehindRouterHost,
	signInSeeded
} from './harness';

attachFailureDump();

test('DNS, Traefik, Services, IP sets, and Firewall pages', async ({ page }) => {
	const { inst, seed } = await cloneSeededHashi('core-infra');
	try {
		await signInSeeded(page, inst, seed);

		// DNS: the observed zone with the decisions from setup; a changed decision survives a reload.
		await page.getByRole('link', { name: 'DNS' }).first().click();
		await expect(page).toHaveURL(/\/dns$/);
		const records = page.getByRole('table', { name: 'DNS records' });
		await expect(records.getByRole('row', { name: /^svc1 A / })).toContainText('imported');
		await expect(records.getByRole('row', { name: /^@ SOA / })).toContainText('protected');
		// A record Hashi doesn't own has a way into the editor: it is marked for import on the Import tab (bug 116).
		const take = records.getByRole('button', { name: /^Import .+ to edit$/ }).first();
		const [, takeName, takeType] = /^Import (.+) (\S+) to edit$/.exec(
			(await take.getAttribute('aria-label'))!
		)!;
		await take.click();
		await expect(page).toHaveURL(/\?tab=import$/);
		const marked = page.getByRole('radiogroup', { name: `Decision for ${takeName} ${takeType}` });
		await expect(marked.getByRole('radio', { name: 'Import' })).toHaveAttribute(
			'aria-checked',
			'true'
		);
		await marked.getByRole('radio', { name: 'Leave' }).click();
		// "Import all shown" sets every importable row the filter shows; nothing is sent until Save decisions.
		const importFilter = page.getByRole('tabpanel').getByLabel('Filter records');
		await importFilter.fill('svc29');
		await page.getByRole('button', { name: 'Import shown (1)' }).click();
		const svc29 = page.getByRole('radiogroup', { name: 'Decision for svc29 CNAME' });
		await expect(svc29.getByRole('radio', { name: 'Import' })).toHaveAttribute(
			'aria-checked',
			'true'
		);
		await expect(page.getByRole('button', { name: 'Import shown (0)' })).toBeDisabled();
		await svc29.getByRole('radio', { name: 'Leave' }).click();
		await importFilter.fill('');
		await page.getByRole('tab', { name: 'Import' }).click();
		await expect(page).toHaveURL(/\?tab=import$/);
		const svc2 = page.getByRole('radiogroup', { name: 'Decision for svc2 CNAME' });
		await expect(svc2.getByRole('radio', { name: 'Remove' })).toHaveAttribute(
			'aria-checked',
			'true'
		);
		await svc2.getByRole('radio', { name: 'Leave' }).click();
		await page.getByRole('button', { name: 'Save decisions' }).click();
		await expect(page.getByText('Decisions saved.')).toBeVisible();
		await page.reload();
		await expect(
			page
				.getByRole('radiogroup', { name: 'Decision for svc2 CNAME' })
				.getByRole('radio', { name: 'Leave' })
		).toHaveAttribute('aria-checked', 'true');

		// A manual entry: saving creates a plan that applies right away (low risk) and is verified.
		await page.getByRole('tab', { name: 'Records' }).click();
		await page.getByRole('button', { name: 'Add record' }).click();
		await page.getByLabel('Name', { exact: true }).fill('_hashi-test');
		await page.getByLabel('Values', { exact: true }).fill('192.0.2.10');
		await page.getByLabel('TTL (seconds)').fill('300s');
		await expect(page.getByRole('alert')).toContainText('60–86400 seconds');
		await expect(page.getByRole('button', { name: 'Save', exact: true })).toBeDisabled();
		await page.getByLabel('TTL (seconds)').fill('');
		await page.getByRole('button', { name: 'Save', exact: true }).click();
		await expect(page.getByRole('status')).toContainText('1 created');
		const entry = records.getByRole('row', { name: /^_hashi-test A / });
		await expect(entry).toContainText('user');
		await expect(entry).toContainText('192.0.2.10');
		await expect(page.getByRole('button', { name: 'Edit @ NS' })).toHaveCount(0);
		await expect(page.getByRole('button', { name: 'Edit @ SOA' })).toHaveCount(0);

		// Deleting it is high risk: it waits on Pending changes until approved with the passkey.
		await page.getByRole('button', { name: 'Edit _hashi-test A' }).click();
		await page.getByRole('button', { name: 'Delete record' }).click();
		await expect(page.getByRole('status')).toContainText('pending');
		await expect(page.getByRole('link', { name: /1 pending change/ })).toBeVisible();
		await page.reload();
		await expect(page.getByRole('link', { name: /1 pending change/ })).toBeVisible();
		await page.getByRole('button', { name: 'Add record' }).click();
		await page.getByLabel('Name', { exact: true }).fill('b._hashi-test');
		await page.getByLabel('Values', { exact: true }).fill('192.0.2.11');
		await page.getByRole('button', { name: 'Save', exact: true }).click();
		await expect(page.getByRole('status')).toContainText(
			'b._hashi-test A saved · Applied · 1 created'
		);
		// Bug 151: while the plans load, Recent runs claims nothing; "None" only once loaded.
		let releasePlans = () => {};
		const plansHeld = new Promise<void>((r) => (releasePlans = r));
		const plansHandler = async (route: Parameters<Parameters<typeof page.route>[1]>[0]) => {
			await plansHeld;
			await route.continue().catch(() => {});
		};
		await page.route('**/api/sync/plans', plansHandler);
		await page.getByRole('link', { name: /1 pending change/ }).click();
		await expect(page).toHaveURL(/\/changes$/);
		await expect(page.getByRole('heading', { name: 'Recent runs' })).toBeVisible();
		await expect(page.getByText('None', { exact: true })).toHaveCount(0);
		await page.unroute('**/api/sync/plans', plansHandler);
		releasePlans();
		await expect(page.getByText('Delete DNS records in example.com')).toBeVisible();
		await expect(page.getByText('192.0.2.10  TTL zone')).toBeVisible();
		await page.getByRole('button', { name: 'Approve and apply' }).click();
		await expect(page.getByRole('status')).toContainText('1 deleted');
		await expect(page.getByText('No pending changes')).toBeVisible();
		await page.getByRole('link', { name: 'DNS' }).first().click();
		await expect(records.getByRole('row', { name: /^_hashi-test A / })).toHaveCount(0);

		// Traefik: the host from setup with the files Hashi applied; the certificate is served by it; "Renew" plans.
		await page.getByRole('link', { name: 'Traefik' }).first().click();
		await expect(page).toHaveURL(/\/traefik$/);
		await expect(page.getByText('v3.7.16')).toBeVisible();
		const files = page.getByRole('list', { name: 'Files on edge' });
		await expect(files).toContainText('40-hashi-security.yml');
		await expect(files).toContainText('example.com.crt');
		await expect(files).not.toContainText('example.com.key');
		await page.getByRole('button', { name: 'Check and sync' }).click();
		await expect(page.getByRole('status')).toContainText('edge: no changes');
		await page.getByRole('tab', { name: 'Certificates' }).click();
		await expect(page).toHaveURL(/\?tab=certificates$/);
		const certs = page.getByRole('list', { name: 'Certificates' });
		await expect(certs).toContainText('example.com, *.example.com');
		await expect(certs).toContainText('1/1 hosts');
		await expect(certs).toContainText('Hashi dev');
		await page.getByRole('button', { name: 'Renew' }).click();
		await expect(page.getByRole('status')).toContainText('example.com renewed');
		await expect(certs).toContainText('0/1 hosts');
		await page.getByRole('tab', { name: 'Hosts' }).click();
		await page.getByRole('button', { name: 'Check and sync' }).click();
		await expect(page.getByRole('status')).toContainText('1 certificate');
		await page.getByRole('tab', { name: 'Certificates' }).click();
		await expect(certs).toContainText('1/1 hosts');

		// Services: admin read-only; create Search with route/rewrite, disable, and delete with passkey reauth.
		await page.getByRole('link', { name: 'Services' }).first().click();
		await expect(page).toHaveURL(/\/services$/);
		await expect(page.getByRole('link', { name: /Hashi\s*system/ })).toBeVisible();
		await page.getByRole('button', { name: 'Add service' }).click();
		await page.getByLabel('Name', { exact: true }).fill('Search');
		await page.getByLabel('Public domain').fill('search');
		await page.getByLabel('Address').fill('192.0.2.20');
		await page.getByLabel('Port').fill('8080');
		await page.getByRole('button', { name: 'Save and publish' }).click();
		await expect(page.getByRole('status')).toContainText('1 Traefik host');
		await page.getByRole('link', { name: /^Search/ }).click();
		await expect(page).toHaveURL(/\/services\/[0-9A-Z]+$/);
		await page.getByLabel('Advanced routes').click();
		await page.getByRole('button', { name: 'Add route' }).click();
		await page.getByLabel('Path', { exact: true }).fill('/api');
		await page.getByLabel('Rewrite', { exact: true }).click();
		await page.getByRole('option', { name: 'strip prefix' }).click();
		await page.getByRole('button', { name: 'Save and publish' }).click();
		await expect(page.getByRole('status')).toContainText('1 Traefik host');
		await page.getByRole('tab', { name: 'Rendered config' }).click();
		await expect(page.getByText(/stripPrefix/)).toBeVisible();
		await page.getByRole('button', { name: 'Disable' }).click();
		await expect(page.getByRole('status')).toContainText('1 Traefik host');
		await expect(page.getByText('Off', { exact: true })).toBeVisible();
		await page.getByRole('button', { name: 'Delete' }).click();
		await page.getByRole('button', { name: 'Delete service' }).click();
		await expect(page).toHaveURL(/\/services$/);
		await expect(page.getByRole('link', { name: /^Search/ })).toHaveCount(0);

		// IP sets (05a): system sets read-only; nested set, loop refusal, Bug 89 pagination, address path, delete guard.
		await page.getByRole('link', { name: 'IP sets' }).first().click();
		await expect(page).toHaveURL(/\/ip-sets$/);
		await expect(page.getByRole('link', { name: /^private-networks/ })).toBeVisible();
		await page.getByRole('button', { name: 'Add set' }).click();
		await page.getByLabel('Name', { exact: true }).fill('home');
		await page.getByLabel('IP address').fill('192.0.2.44');
		await page.getByRole('button', { name: 'Create set' }).click();
		await expect(page).toHaveURL(/\/ip-sets\/[0-9A-Z]+$/);
		await expect(page.getByRole('heading', { name: 'home' })).toBeVisible();
		await page.getByRole('button', { name: 'Add item' }).first().click();
		await page.getByRole('radio', { name: 'CIDR' }).click();
		await page.getByLabel('Prefix').fill('198.51.100.9/24');
		await page.getByRole('button', { name: 'Add item' }).last().click();
		await expect(page.getByRole('status')).toContainText('Item added.');
		await expect(
			page.getByRole('tabpanel', { name: 'Items' }).getByText('198.51.100.0/24')
		).toBeVisible();
		const homeURL = page.url();
		await page.getByRole('link', { name: 'IP sets' }).first().click();
		await page.getByRole('button', { name: 'Add set' }).click();
		await page.getByLabel('Name', { exact: true }).fill('office');
		await page.getByRole('radio', { name: 'IP set' }).click();
		await page.getByRole('button', { name: 'IP set', exact: true }).click();
		await expect(page.getByLabel('Find a set')).toBeVisible(); // bug 152
		await page.getByRole('option', { name: /^home/ }).click();
		await page.getByRole('button', { name: 'Create set' }).click();
		await expect(page.getByRole('heading', { name: 'office' })).toBeVisible();
		await page.goto(homeURL);
		await page.getByRole('button', { name: 'Add item' }).first().click();
		await page.getByRole('radio', { name: 'IP set' }).click();
		await page.getByRole('button', { name: 'IP set', exact: true }).click();
		await page.getByRole('option', { name: /^office/ }).click();
		await page.getByRole('button', { name: 'Add item' }).last().click();
		await expect(page.getByRole('alert')).toContainText('home → office → home');
		await page.getByRole('button', { name: 'Cancel' }).click();
		// Bug 89: resolved pagination.
		await page.getByRole('link', { name: 'IP sets' }).first().click();
		await page.getByRole('button', { name: 'Add set' }).click();
		await page.getByLabel('Name', { exact: true }).fill('big');
		await page.getByLabel('IP address').fill('10.0.0.0');
		await page.getByRole('button', { name: 'Create set' }).click();
		await expect(page.getByRole('heading', { name: 'big' })).toBeVisible();
		const bigID = page.url().split('/').pop()!;
		const csrf = (await (await page.request.get(`${inst.baseURL}/api/auth/session`)).json())
			.csrf_token;
		for (let i = 1; i <= 201; i++) {
			const r = await page.request.post(`${inst.baseURL}/api/ip-sets/${bigID}/elements`, {
				headers: { 'X-Hashi-CSRF': csrf },
				data: { item: { type: 'cidr', prefix: `10.${i}.0.0/24` } }
			});
			expect(r.status()).toBe(200);
		}
		await page.reload();
		await page.getByRole('tab', { name: 'Resolved' }).click();
		const resolvedTab = page.getByRole('tabpanel', { name: 'Resolved' });
		await expect(resolvedTab.getByText('Showing 200 of 202 ranges')).toBeVisible();
		await expect(resolvedTab.getByText('10.201.0.0/24')).toHaveCount(0);
		await resolvedTab.getByRole('button', { name: 'Show more' }).click();
		await expect(resolvedTab.getByText('10.201.0.0/24')).toBeVisible();
		await expect(resolvedTab.getByRole('button', { name: 'Show more' })).toHaveCount(0);
		await page.goto(`${inst.baseURL}/ip-sets/address?ip=192.0.2.44`);
		await expect(page.getByRole('heading', { name: '192.0.2.44' })).toBeVisible();
		await expect(page.getByText('office › home › 192.0.2.44 (ip)')).toBeVisible();
		await page.goto(homeURL);
		await page.getByRole('tab', { name: 'Used by' }).click();
		await expect(page.getByRole('link', { name: 'office' })).toBeVisible();
		await expect(page.getByRole('button', { name: 'Delete set' })).toBeDisabled();

		// Firewall pages (05): rendered table, UDP service pending, behind-router host.
		await page.getByRole('link', { name: 'Firewall hosts' }).first().click();
		await page.getByRole('link', { name: 'Open edge-a' }).click();
		await expect(page.getByRole('heading', { name: 'edge-a' })).toBeVisible();
		await page.getByRole('tab', { name: 'Generated' }).click();
		await expect(page.getByText('"name": "hashi"').first()).toBeVisible();
		await expect(page.getByRole('tab', { name: 'Legacy script' })).toHaveCount(0);
		await page.getByRole('link', { name: 'Services' }).first().click();
		await page
			.getByRole('button', { name: /Add service/ })
			.first()
			.click();
		await page.getByLabel('Name', { exact: true }).fill('Game');
		await page.getByRole('combobox', { name: 'Protocol' }).click();
		await page.getByRole('option', { name: 'UDP on its own public port' }).click();
		await page.getByLabel('Address').fill('10.32.0.40');
		await page.getByLabel('Port', { exact: true }).fill('19132');
		await page.getByLabel('Public port').fill('19132');
		await page.getByRole('button', { name: 'Save and publish' }).click();
		await expect(page.getByRole('status')).toContainText('pending');
		await createBehindRouterHost(page, inst.baseURL, 'home-a');
		await page.goto(`${inst.baseURL}/firewall`);
		await page.screenshot({ path: 'test-results/firewall-hosts.png', fullPage: true });
	} finally {
		await inst.stop();
	}
});
