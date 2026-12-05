import AxeBuilder from '@axe-core/playwright';
import { expect, test } from '@playwright/test';
import { attachFailureDump, cloneSeededHashi, signInSeeded } from './harness';

attachFailureDump();

// S11 visual tests (10-ui §2, 13.2 gate): every top-level page in all four built-in themes keeps readable contrast
// (axe), fits a 390 px phone without sideways scrolling, sets its document title, and writes screenshots.
// Each theme runs as an independent parallel test against its own cloned Hashi instance.
const PAGES = [
	'/changes',
	'/services',
	'/dns',
	'/traefik',
	'/firewall',
	'/pulse',
	'/overview',
	'/security',
	'/ip-sets',
	'/ip-sets/address',
	'/rule-sets',
	'/status',
	'/public-pages',
	'/scripts',
	'/activity',
	'/connections',
	'/settings?category=appearance'
];

const THEMES: [string, string][] = [
	['linen', 'Warm Linen'],
	['graphite', 'Graphite'],
	['verdant', 'Verdant'],
	['violet', 'Violet Night']
];

for (const [id, name] of THEMES) {
	test(`visual & contrast sweep: ${name} (${id})`, async ({ page }) => {
		test.setTimeout(150_000);
		const { inst, seed } = await cloneSeededHashi(`visual-${id}`);
		try {
			await signInSeeded(page, inst, seed);
			await page.goto(`${inst.baseURL}/services`);
			await page.getByRole('button', { name: 'Theme', exact: true }).click();
			await page.getByRole('menuitemradio', { name }).click();
			await expect(page.locator('html')).toHaveAttribute('data-theme', id);
			await expect
				.poll(async () =>
					(await page.request.get(`${inst.baseURL}/api/settings/appearance`)).json()
				)
				.toMatchObject({ theme: id });

			for (const path of PAGES) {
				await page.goto(`${inst.baseURL}${path}`);
				await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
				await expect(page.locator('html')).toHaveAttribute('data-theme', id);
				await expect(page, `title of ${path}`).toHaveTitle(/^[^·]+ · Hashi$/);
				await page.waitForLoadState('networkidle');
				const axe = await new AxeBuilder({ page }).withRules(['color-contrast']).analyze();
				expect(
					axe.violations.flatMap((v) =>
						v.nodes.map((n) => `${n.target.join(' ')}: ${n.failureSummary}`)
					),
					`contrast in ${id} on ${path}`
				).toEqual([]);
				await page.setViewportSize({ width: 390, height: 844 });
				expect(
					await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
					`${path} is wider than a phone in ${id}`
				).toBe(true);
				const slug = path.replace(/[^a-z]+/g, '-').replace(/^-|-$/g, '');
				await page.screenshot({
					path: `test-results/visual/${id}-${slug}-phone.png`,
					fullPage: true
				});
				await page.setViewportSize({ width: 1280, height: 800 });
				await page.screenshot({ path: `test-results/visual/${id}-${slug}.png`, fullPage: true });
			}
		} finally {
			await inst.stop();
		}
	});
}
