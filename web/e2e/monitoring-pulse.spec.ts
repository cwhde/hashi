import { expect, test } from '@playwright/test';
import { attachFailureDump, cloneSeededHashi, signInSeeded } from './harness';

attachFailureDump();

test('Status, Notifications, AdGuard, and Pulse agent flows', async ({ page, request }) => {
	const { inst, seed } = await cloneSeededHashi('monitoring-pulse');
	try {
		await signInSeeded(page, inst, seed);

		// Status: Hashi's own endpoint is checked; create user TCP check, Test now, Pause, verify public status/apps.
		await page.getByRole('link', { name: 'Status', exact: true }).first().click();
		await expect(page).toHaveURL(/\/status$/);
		await expect(page.getByRole('link', { name: /Hashi/ }).first()).toBeVisible({
			timeout: 30_000
		});
		await page.getByRole('button', { name: 'Add check' }).click();
		await page.getByLabel('Name', { exact: true }).fill('E2E port');
		await page.getByLabel('Target').fill('127.0.0.1:1');
		await expect(page.getByRole('button', { name: 'Add check' }).last()).toBeEnabled();
		await page.getByRole('combobox', { name: 'Type' }).click();
		await page.getByRole('option', { name: 'TCP', exact: true }).click();
		await page.getByRole('button', { name: 'Add check' }).last().click();
		await expect(page).toHaveURL(/\/status\/[0-9A-Z]+$/);
		await expect(page.getByRole('heading', { name: 'E2E port' })).toBeVisible();
		await expect(page.getByRole('radio', { name: '1h' })).toHaveAttribute('aria-checked', 'true'); // bug 88
		await expect(page.getByText('Collecting 1h data (first point after 1 minute).')).toBeVisible();
		await page.getByRole('switch', { name: 'Public status page' }).click();
		await page.getByRole('button', { name: 'Save', exact: true }).last().click();
		await expect(page.getByRole('status')).toContainText('Saved.');
		await page.getByRole('button', { name: 'Test now' }).click();
		await expect(page.locator('ul[aria-live="polite"] li')).toContainText(/tcp.*refused/);
		// Pause sends only the pause: an unsaved group edit is neither stored nor lost (bug 59).
		const checkURL = `${inst.baseURL}/api/monitor/endpoints/${page.url().split('/').pop()}`;
		const group = (await (await page.request.get(checkURL)).json()).endpoint.group;
		await page.getByLabel('Group', { exact: true }).fill('Unsaved group');
		await page.getByRole('button', { name: 'Pause' }).click();
		await expect(page.getByRole('button', { name: 'Resume' })).toBeVisible();
		const paused = (await (await page.request.get(checkURL)).json()).endpoint;
		expect([paused.paused, paused.group]).toEqual([true, group]);
		await expect(page.getByLabel('Group', { exact: true })).toHaveValue('Unsaved group');
		await page.getByLabel('Group', { exact: true }).fill(group);
		await page.getByRole('button', { name: 'Resume' }).click();
		await expect(page.getByRole('button', { name: 'Pause' })).toBeVisible();
		// Public status page shows the endpoint without target and never exposes admin routes.
		await page.waitForTimeout(16_000); // past the 15 s public cache
		const pub = await (await request.get(`${inst.statusURL}/api/public/status`)).json();
		expect(JSON.stringify(pub)).toContain('E2E port');
		expect(JSON.stringify(pub)).not.toContain('127.0.0.1');
		expect((await request.get(`${inst.statusURL}/api/auth/session`)).status()).toBe(404);
		expect((await request.get(`${inst.statusURL}/settings`)).status()).toBe(404);
		const visitor = await page.context().newPage();
		await visitor.goto(inst.statusURL);
		await expect(visitor.getByRole('heading', { name: /status/ })).toBeVisible();
		await expect(visitor.getByText('E2E port')).toBeVisible();
		await visitor.goto(inst.appsURL);
		await expect(visitor.getByRole('textbox', { name: 'Search' })).toBeVisible();
		await expect(visitor.getByText(/hosts online/)).toHaveCount(0); // bug 147
		await visitor.close();

		// Notifications: empty state, create provider, rename without re-entering secret, remove.
		await page.goto(`${inst.baseURL}/activity`);
		await page.getByRole('tab', { name: 'Alerts' }).click();
		await expect(page.getByText('No provider configured')).toBeVisible();
		await page.getByRole('link', { name: 'Notification settings' }).click();
		await expect(page.getByText('No providers.')).toBeVisible();
		await page.getByRole('button', { name: 'Add provider' }).click();
		await page.getByLabel('Name', { exact: true }).fill('Bot');
		await page.getByLabel('Bot token').fill('123:e2e-token');
		await page.getByLabel('Chat ID').fill('123');
		await page.getByRole('button', { name: 'Add provider' }).last().click();
		await expect(page.getByText('Telegram · chat 123')).toBeVisible();
		await page.getByRole('button', { name: 'Edit Bot' }).click();
		await page.getByLabel('Name', { exact: true }).fill('My Telegram');
		await page.getByRole('button', { name: 'Save changes' }).click();
		await expect(page.getByRole('button', { name: 'Edit My Telegram' })).toBeVisible();
		await expect(page.getByText('Telegram · chat 123')).toBeVisible();
		await page.getByRole('button', { name: 'Remove My Telegram' }).click();
		await expect(page.getByText('No providers.')).toBeVisible();

		// AdGuard: empty section & HTTP hides TLS server name (bug 90).
		await page.goto(`${inst.baseURL}/connections`);
		await expect(page.getByText('No AdGuard instances')).toBeVisible();
		await page.getByRole('button', { name: 'Add connection' }).click();
		await page.getByRole('menuitem', { name: 'AdGuard Home' }).click();
		await expect(page.getByLabel('TLS server name')).toBeVisible();
		await page.getByLabel('Target').click();
		await page.getByRole('option', { name: 'Address set' }).click();
		await page.locator('#ag-scheme').click();
		await page.getByRole('option', { name: 'HTTP', exact: true }).click();
		await expect(page.getByLabel('TLS server name')).toHaveCount(0);
		await expect(page.locator('#ag-port')).toHaveValue('80');
		await page.getByRole('button', { name: 'Cancel' }).click();

		// Pulse: token shown once, heartbeat, pin main address (bug 22), DNS tabs, route-to-agent (bug 198), remove.
		await page.goto(`${inst.baseURL}/pulse`);
		await page.getByRole('link', { name: 'Add agent' }).click();
		await expect(page).toHaveURL(/\/connections$/);
		await page.getByLabel('Name').fill('e2e-box');
		await page.getByRole('button', { name: 'Create agent' }).click();
		const command = page.getByText(/--token hp_/);
		await expect(command).toBeVisible();
		const line = (await command.textContent()) ?? '';
		const agentId = /--id (\S+)/.exec(line)?.[1] ?? '';
		const agentToken = /--token (\S+)/.exec(line)?.[1] ?? '';
		await page.getByRole('button', { name: 'Done' }).click();
		const beat = await page.request.post(`${inst.baseURL}/api/pulse/${agentId}/heartbeat`, {
			headers: { Authorization: `Bearer ${agentToken}` },
			data: {
				version: 'e2e',
				hostname: 'e2e-host',
				candidates: [
					{ interface: 'eth0', address: '10.9.8.7' },
					{ interface: 'wg0', address: '10.9.8.8' }
				]
			}
		});
		expect(beat.status()).toBe(200);
		await page.goto(`${inst.baseURL}/pulse`);
		await expect(page.getByRole('cell', { name: '10.9.8.7' })).toBeVisible();
		await page.getByRole('link', { name: 'e2e-box' }).click();
		await expect(page.getByText('wg0')).toBeVisible();
		await page.getByRole('radio', { name: '10.9.8.8' }).click();
		await expect(page.getByRole('status')).toContainText('Pinned to 10.9.8.8.');
		await page.goto(`${inst.baseURL}/pulse`);
		await expect(page.getByRole('cell', { name: /10\.9\.8\.8/ })).toBeVisible();
		await page.goto(`${inst.baseURL}/dns?tab=agents`);
		await expect(page.getByText('e2e-box.hashi.home.arpa')).toBeVisible();
		await page.goto(`${inst.baseURL}/dns?tab=adguard`);
		await expect(page.getByText('No AdGuard instance')).toBeVisible();
		await page.goto(`${inst.baseURL}/services`);
		await page.getByRole('button', { name: 'Add service' }).click();
		await page.getByLabel('Name', { exact: true }).fill('Routed');
		await page.getByLabel('Public domain').fill('routed');
		await page.getByLabel('Address').fill('192.0.2.30');
		await page.getByLabel('Port').fill('8080');
		await page.getByRole('button', { name: 'Save and publish' }).click();
		await expect(page.getByRole('status')).toContainText('Saved');
		await page.getByRole('link', { name: /^Routed/ }).click();
		await page.getByLabel('Advanced routes').click();
		await page.getByRole('button', { name: 'Add route' }).click();
		await page.getByLabel('Path', { exact: true }).fill('/api');
		await page.getByLabel('Route targets').fill('agent:e2e-box:9000');
		await page.getByRole('button', { name: 'Save and publish' }).click();
		await expect(page.getByRole('status')).toContainText('Saved');
		await page.reload();
		await expect(page.getByLabel('Route targets')).toHaveValue('agent:e2e-box:9000');
		await page.getByRole('tab', { name: 'Rendered config' }).click();
		await expect(page.getByText(/10\.9\.8\.8:9000/)).toBeVisible();
		await page.getByRole('button', { name: 'Delete' }).click();
		await page.getByRole('button', { name: 'Delete service' }).click();
		await expect(page).toHaveURL(/\/services$/);
		await page.goto(`${inst.baseURL}/connections`);
		await page.getByRole('button', { name: 'Actions for e2e-box' }).click();
		await page.getByRole('menuitem', { name: 'Remove' }).click();
		await expect(page.getByRole('alertdialog')).toContainText('Remove e2e-box?');
		await page.getByRole('button', { name: 'Remove agent' }).click();
		await expect(page.getByRole('button', { name: 'Actions for e2e-box' })).toHaveCount(0);
	} finally {
		await inst.stop();
	}
});
