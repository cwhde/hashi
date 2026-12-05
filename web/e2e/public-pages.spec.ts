import { expect, test } from '@playwright/test';
import { execFileSync } from 'node:child_process';
import { createServer } from 'node:http';
import type { AddressInfo } from 'node:net';
import { join } from 'node:path';
import { attachFailureDump, cloneSeededHashi, createHttpService, signInSeeded } from './harness';
import { publicChartKeys, publicPagesEditor, publicPagesSeen } from './public-pages';

attachFailureDump();

test('Themes, Settings, Public pages assets, and Public pages editor', async ({ page }) => {
	const { inst, seed } = await cloneSeededHashi('public-pages');
	try {
		await signInSeeded(page, inst, seed);

		// Seed one service (`Guarded`) and one public status check (`E2E port`) so this spec is 100% standalone.
		await createHttpService(page, inst.baseURL, {
			name: 'Guarded',
			domain: 'guarded',
			address: '192.0.2.21',
			port: '8080'
		});
		await page.goto(`${inst.baseURL}/status`);
		await page.getByRole('button', { name: 'Add check' }).click();
		await page.getByLabel('Name', { exact: true }).fill('E2E port');
		await page.getByLabel('Target').fill('127.0.0.1:1');
		await page.getByRole('combobox', { name: 'Type' }).click();
		await page.getByRole('option', { name: 'TCP', exact: true }).click();
		await page.getByRole('button', { name: 'Add check' }).last().click();
		await expect(page).toHaveURL(/\/status\/[0-9A-Z]+$/);
		const endpointId = page.url().split('/').pop()!;
		await page.getByRole('switch', { name: 'Public status page' }).click();
		await page.getByRole('button', { name: 'Save', exact: true }).last().click();
		await expect(page.getByRole('status')).toContainText('Saved.');
		// Seed closed 5-minute rollup buckets so the 24h response-time chart renders deterministically
		// without waiting up to 5 real-world minutes for a wall-clock bucket boundary.
		execFileSync('python3', [
			'-c',
			`import sqlite3, sys, time
db, eid = sys.argv[1], sys.argv[2]
now = int(time.time()) * 1000
base = now - (now % 300_000)
con = sqlite3.connect(db, timeout=5)
for i in range(4, 0, -1):
    con.execute(
        "INSERT OR REPLACE INTO monitor_rollups (endpoint_id, check_id, resolution, bucket, count, ok_count, min_ms, max_ms, avg_ms, p95_ms) VALUES (?, '', 300, ?, 5, 5, 12, 28, 18, 26)",
        (eid, base - i * 300_000),
    )
con.commit()
con.close()`,
			join(inst.dir, 'hashi.db'),
			endpointId
		]);

		// Theme persistence + accent tab icon (bug 159).
		await page.getByRole('button', { name: 'Theme', exact: true }).click();
		await page.getByRole('menuitemradio', { name: 'Violet Night' }).click();
		await expect(page.locator('html')).toHaveAttribute('data-theme', 'violet');
		await expect
			.poll(async () => (await page.request.get(`${inst.baseURL}/api/settings/appearance`)).json())
			.toMatchObject({ theme: 'violet' });
		await page.evaluate(() => localStorage.removeItem('hashi.theme'));
		await page.reload();
		await expect(page.locator('html')).toHaveAttribute('data-theme', 'violet');
		await expect(page.locator('link[rel="icon"][data-hashi]')).toHaveAttribute(
			'href',
			/%23e6cf62/i
		);
		await page.goto(`${inst.baseURL}/public-pages`);
		await expect(page.getByRole('button', { name: 'E2E port on the status page' })).toHaveAttribute(
			'aria-pressed',
			'true'
		);

		// S11 custom theme, contrast validation, reduce transparency, overview widgets, UTC/local time.
		await page.goto(`${inst.baseURL}/settings?category=appearance`);
		await page.getByLabel('Muted text colour', { exact: true }).fill('#2a2f36');
		await expect(page.getByRole('button', { name: 'Insufficient contrast' })).toBeDisabled();
		await expect(page.getByText(/Muted text on the surface is too faint/)).toBeVisible();
		await page.getByLabel('Muted text colour', { exact: true }).fill('#9da6b2');
		await page.getByLabel('Accent colour', { exact: true }).fill('#14b8a6');
		await page.getByRole('radio', { name: 'Round' }).click();
		await page.getByRole('button', { name: 'Save theme' }).click();
		await expect(page.getByRole('status')).toHaveText('Saved');
		await expect(page.locator('html')).toHaveAttribute('data-theme', 'custom');
		await page.reload();
		await expect(page.locator('html')).toHaveAttribute('data-theme', 'custom');
		expect(
			await page.evaluate(() =>
				getComputedStyle(document.documentElement).getPropertyValue('--h-accent')
			)
		).toBe('#14b8a6');
		const pubLook = await (await page.request.get(`${inst.appsURL}/api/public/apps`)).json();
		expect(pubLook).toMatchObject({ theme: 'custom', custom_theme: { accent: '#14b8a6' } });
		await page.setViewportSize({ width: 390, height: 844 });
		expect(
			await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
			'the appearance settings are wider than a phone'
		).toBe(true);
		await page.screenshot({ path: 'test-results/s11-custom-theme-phone.png', fullPage: true });
		await page.setViewportSize({ width: 1280, height: 800 });
		await page.getByRole('switch', { name: /Reduce transparency/ }).click();
		await expect(page.locator('html')).toHaveAttribute('data-solid', '');
		await expect
			.poll(async () => (await page.request.get(`${inst.baseURL}/api/settings/appearance`)).json())
			.toMatchObject({ reduce_transparency: true });
		await page.getByRole('button', { name: 'Reset to Warm Linen' }).click();
		await expect(page.locator('html')).toHaveAttribute('data-theme', 'linen');
		await expect(page.getByRole('button', { name: /Reset to/ })).toHaveCount(0); // bug 130
		const widgetList = page.getByRole('list', { name: 'Overview widgets' }).getByRole('listitem');
		await page.getByRole('switch', { name: 'Show Recent activity' }).click();
		await expect(page.getByRole('switch', { name: 'Show Recent activity' })).not.toBeChecked();
		await page.getByRole('button', { name: 'Move Edge hosts up' }).click();
		await expect(widgetList.nth(2)).toContainText('Edge hosts');
		await page.goto(`${inst.baseURL}/overview`);
		await expect(page.getByRole('main').getByRole('heading', { level: 2 })).toHaveText([
			'Changes waiting',
			'Needs attention',
			'Edge hosts',
			'Service health',
			'Security, last 24 h',
			'Certificates'
		]);
		await page.goto(`${inst.baseURL}/settings?category=appearance`);
		await page.getByRole('button', { name: 'Move Edge hosts down' }).click();
		await expect(widgetList.nth(3)).toContainText('Edge hosts');
		await page.getByRole('switch', { name: 'Show Recent activity' }).click();
		await expect(page.getByRole('switch', { name: 'Show Recent activity' })).toBeChecked();

		// UTC times & unsaved leave dialog (bug 108).
		await page.goto(`${inst.baseURL}/settings?category=general`);
		await page.getByRole('radio', { name: 'UTC' }).click();
		await page.getByRole('link', { name: 'Activity' }).first().click();
		await page
			.getByRole('alertdialog', { name: 'Leave without saving?' })
			.getByRole('button', { name: 'Stay' })
			.click();
		await expect(page).toHaveURL(/category=general/);
		await expect(page.getByRole('radio', { name: 'UTC' })).toBeChecked();
		await page.getByRole('button', { name: 'Save', exact: true }).click();
		await expect(page.getByRole('status')).toContainText('Saved');
		await page.goto(`${inst.baseURL}/activity`);
		await expect(page.getByRole('cell', { name: /UTC/ }).first()).toBeVisible();
		await page.goto(`${inst.baseURL}/settings?category=general`);
		await page.getByRole('radio', { name: 'Local time' }).click();
		await page.getByRole('button', { name: 'Save', exact: true }).click();
		await expect(page.getByRole('status')).toContainText('Saved');

		// Public pages settings, asset source copy (bug 30), app icons (bug 149), 500 check (bug 139).
		await page.goto(`${inst.baseURL}/settings?category=dashboard`);
		await expect(page).toHaveURL(/category=public/);
		await page.getByRole('radio', { name: 'Name' }).click();
		await page.getByRole('switch', { name: 'Show new services by default' }).click();
		await page.getByRole('button', { name: 'Save', exact: true }).click();
		await expect(page.getByRole('status')).toContainText('Saved');
		expect(await (await page.request.get(`${inst.appsURL}/api/public/apps`)).json()).toMatchObject({
			default_sort: 'name'
		});
		const png = Buffer.from(
			'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==',
			'base64'
		);
		const sourceHits: string[] = [];
		const source = createServer((req, res) => {
			sourceHits.push(req.url ?? '');
			const pages: Record<string, string> = {
				'/logo/': '<a href="?C=N;O=D">Name</a><a href="/">Parent</a><a href="2k/">2k/</a>',
				'/logo/2k/': '<a href="logo_w_bd.png">logo_w_bd.png</a><a href="notes.txt">notes.txt</a>'
			};
			if (req.url === '/logo/2k/logo_w_bd.png') {
				res.setHeader('Content-Type', 'image/png');
				res.end(png);
			} else if (req.url && pages[req.url]) res.end(pages[req.url]);
			else res.writeHead(404).end();
		});
		await new Promise<void>((done) => source.listen(0, '127.0.0.1', done));
		const sourceURL = `http://127.0.0.1:${(source.address() as AddressInfo).port}/`;
		await page.goto(`${inst.baseURL}/settings?category=public`);
		await page.getByLabel('Asset source').fill(sourceURL);
		await page.getByRole('button', { name: 'Save', exact: true }).click();
		await expect(page.getByRole('status')).toContainText('Saved');
		await page.getByRole('button', { name: 'Choose Dark theme logo from the source' }).click();
		const folder = page.getByRole('dialog');
		await folder.getByRole('button', { name: '2k' }).click();
		await expect(folder.getByText('notes.txt')).toHaveCount(0);
		await folder.getByRole('button', { name: 'logo_w_bd.png' }).click();
		await page
			.getByLabel('Upload Light theme logo')
			.setInputFiles({ name: 'light.png', mimeType: 'image/png', buffer: png });
		await page.getByLabel('Upload Icon').setInputFiles({
			name: 'icon.svg',
			mimeType: 'image/svg+xml',
			buffer: Buffer.from(
				'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1"><rect width="1" height="1"/></svg>'
			)
		});
		await expect(page.getByRole('list', { name: 'Public page assets' })).toContainText(
			'logo/2k/logo_w_bd.png'
		);
		await page.screenshot({ path: 'test-results/13-8-look.png', fullPage: true });
		await page.getByRole('button', { name: 'Save', exact: true }).click();
		await expect(page.getByRole('status')).toContainText('Saved');
		const seenBefore = sourceHits.length;
		await page.goto(inst.appsURL);
		const title = (await (await page.request.get(`${inst.appsURL}/api/public/apps`)).json()).title;
		await expect(
			page.getByRole('heading', { level: 1 }).getByRole('img', { name: title })
		).toBeVisible();
		await expect(page.locator('link[rel="icon"][href^="/assets/icon?v="]')).toHaveCount(1);
		await page.screenshot({ path: 'test-results/13-8-public-apps.png' });
		const icon = await page.request.get(`${inst.appsURL}/assets/icon`);
		expect(icon.headers()['content-type']).toBe('image/svg+xml');
		expect(icon.headers()['content-security-policy']).toContain("default-src 'none'");
		expect(sourceHits.slice(seenBefore), 'the public page loaded from the source').toEqual([]);
		source.close();

		await page.goto(`${inst.baseURL}/public-pages`);
		await page.getByRole('button', { name: 'Icon of Guarded' }).click();
		await expect(page.getByRole('dialog')).toContainText('selfh.st');
		await page
			.getByRole('list', { name: 'Icons' })
			.waitFor({ timeout: 10_000 })
			.catch(() => {});
		await page.screenshot({ path: 'test-results/13-8-icon-picker.png' });
		await page
			.getByLabel('Upload an icon for Guarded')
			.setInputFiles({ name: 'guarded.png', mimeType: 'image/png', buffer: png });
		await expect(page.getByRole('dialog')).toHaveCount(0);
		await expect(
			page.getByRole('button', { name: 'Icon of Guarded' }).locator('img').first()
		).toHaveAttribute('src', /^\/assets\/apps\/service-[^?]+\?v=/);
		await page.goto(inst.appsURL);
		await expect(
			page
				.getByRole('link', { name: /Guarded/ })
				.locator('img')
				.first()
		).toHaveAttribute('src', /^\/assets\/apps\/service-/);
		await page.screenshot({ path: 'test-results/13-8-app-icon.png' });

		for (const url of [inst.appsURL, inst.statusURL]) {
			const crashes: string[] = [];
			page.on('pageerror', (e) => crashes.push(e.message));
			await page.goto(url);
			await expect(page.getByText('Internal Error')).toHaveCount(0);
			await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
			expect(crashes, `${url} threw in the browser`).toEqual([]);
			page.removeAllListeners('pageerror');
		}

		// 13.12: Public pages editor (drag, touch, keyboard, Undo) + public views.
		await publicPagesEditor(page, inst.baseURL);
		const watched = await publicPagesSeen(page, inst.appsURL, inst.statusURL);

		// Default dashboard switch on Add service (10c §3.1) + Monitoring/Firewall settings defaults.
		await page.goto(`${inst.baseURL}/services`);
		await page.getByRole('button', { name: 'Add service' }).click();
		await expect(page.getByRole('button', { name: 'More options', exact: true })).toBeVisible();
		await page.getByRole('button', { name: 'More options' }).click();
		await expect(page.getByRole('switch', { name: 'Show on dashboard' })).not.toBeChecked();
		await page.keyboard.press('Escape');
		await page.goto(`${inst.baseURL}/settings?category=monitoring`);
		await page.getByLabel('Interval (seconds)').fill('120');
		await page.getByRole('button', { name: 'Save', exact: true }).click();
		await expect(page.getByRole('status')).toContainText('Saved');
		await page.goto(`${inst.baseURL}/settings?category=firewall`);
		await expect(page.getByLabel('Default NetBird mode')).toContainText('Peer');
		await page.screenshot({ path: 'test-results/s11-settings-firewall.png', fullPage: true });
		await publicChartKeys(page, inst.statusURL, watched);
	} finally {
		await inst.stop();
	}
});
