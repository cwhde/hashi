import { defineConfig } from '@playwright/test';

// E2E against real Hashi binaries built with `-tags dev` (make test-e2e).
// The `seed` setup project runs the full setup wizard once and snapshots its data dir + passkey credential;
// all feature specs clone that snapshot onto isolated ports and run in parallel.
export default defineConfig({
	testDir: 'e2e',
	fullyParallel: true,
	workers: process.env.CI ? 2 : 4,
	retries: process.env.CI ? 1 : 0,
	timeout: 120_000,
	reporter: process.env.CI ? 'line' : 'list',
	use: { trace: 'retain-on-failure' },
	projects: [
		{ name: 'seed', testMatch: /seed\.setup\.ts/ },
		{
			name: 'chromium',
			dependencies: ['seed'],
			testIgnore: /seed\.setup\.ts/,
			use: { browserName: 'chromium' }
		}
	]
});
