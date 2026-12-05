import { expect, test } from '@playwright/test';
import { execFileSync } from 'node:child_process';
import { attachFailureDump, cloneSeededHashi, signInSeeded, virtualAuthenticator } from './harness';

attachFailureDump();

test('passkeys, sign-out, strict vault mode restarts, and deleting active passkey', async ({
	page
}) => {
	const { inst, seed } = await cloneSeededHashi('auth-vault');
	try {
		await signInSeeded(page, inst, seed);

		// Account: the passkey and this session; the last passkey cannot be deleted.
		await page.goto(`${inst.baseURL}/settings?category=security`);
		await expect(page.getByText('E2E authenticator')).toBeVisible();
		await expect(page.getByText('Current', { exact: true })).toBeVisible();
		await expect(
			page.getByRole('button', { name: 'Delete passkey E2E authenticator' })
		).toBeDisabled();

		// Sign out ends the session server-side; signing in again works with the original passkey.
		await page.getByRole('button', { name: 'Account', exact: true }).first().click();
		await page.getByRole('menuitem', { name: 'Sign out' }).click();
		await expect(page).toHaveURL(/\/login$/);
		const s = await (await page.request.get(`${inst.baseURL}/api/auth/session`)).json();
		expect(s.authenticated).toBe(false);
		await page.getByRole('button', { name: 'Sign in with a passkey' }).click();
		await expect(page).toHaveURL(/\/overview$/);

		// Adding a second USB passkey (bug 37): confirm with existing, duplicate refused, create on USB, link to vault.
		await page.goto(`${inst.baseURL}/settings?category=security`);
		await page.getByRole('button', { name: 'Add passkey' }).first().click();
		const add = page.getByRole('dialog', { name: 'Add a passkey' });
		await expect(add.getByText('Confirm (current step)')).toBeVisible();
		await add.getByLabel('Name').fill('Second key');
		const confirmStep = add.getByRole('button', { name: 'Confirm with passkey' });
		if (await confirmStep.isVisible()) await confirmStep.click();
		await add.getByRole('button', { name: 'Create passkey' }).click();
		await expect(add.getByRole('alert')).toContainText('Passkey already registered');
		await virtualAuthenticator(page, 'usb');
		await add.getByRole('button', { name: 'Create passkey' }).click();
		await expect(add.getByText('“Second key” created')).toBeVisible();
		await page.screenshot({ path: 'test-results/visual/passkey-add-steps.png' });
		await page.setViewportSize({ width: 390, height: 844 });
		await page.screenshot({ path: 'test-results/visual/passkey-add-steps-phone.png' });
		await page.setViewportSize({ width: 1280, height: 800 });
		await add.getByRole('button', { name: 'Link Second key' }).click();
		await expect(add.getByRole('status')).toHaveText('Second key unlocks the vault');
		await add.getByRole('button', { name: 'Done' }).click();
		await expect(page.getByText('Second key').first()).toBeVisible();

		// S12: strict vault mode (02 §5.4). Enable strict mode, unlock after restarts with recovery key and
		// with the PRF-capable USB passkey (`Second key`), then return to service mode.
		await page.getByRole('button', { name: 'Switch to strict mode…' }).click();
		await page.getByRole('button', { name: 'Switch to strict mode', exact: true }).click();
		await expect(page.getByText(/Strict mode enabled/)).toBeVisible();

		await inst.restart();
		await page.reload();
		await expect(page.getByRole('status').getByText('Vault locked', { exact: true })).toBeVisible();
		await page.getByRole('main').getByRole('button', { name: 'Unlock', exact: true }).click();
		await page.getByLabel('Recovery key').fill(seed.recoveryKey);
		await page.getByRole('button', { name: 'Unlock with recovery key' }).click();
		await expect(page.getByRole('status').getByText('Vault locked', { exact: true })).toHaveCount(
			0
		);

		await inst.restart();
		await page.reload();
		await expect(page.getByRole('status').getByText('Vault locked', { exact: true })).toBeVisible();
		await page.getByRole('main').getByRole('button', { name: 'Unlock', exact: true }).click();
		await page.getByRole('button', { name: 'Unlock with passkey' }).click();
		await expect(page.getByRole('status').getByText('Vault locked', { exact: true })).toHaveCount(
			0
		);
		await page.getByRole('button', { name: 'Switch to service mode…' }).click();
		await page.getByRole('button', { name: 'Switch to service mode', exact: true }).click();
		await expect(page.getByText(/Service mode on/)).toBeVisible();

		// Deleting the passkey this session signed in with ends the session: the page goes to sign-in.
		await page.goto(`${inst.baseURL}/settings?category=security`);
		await page.getByRole('button', { name: 'Delete passkey E2E authenticator' }).click();
		await page.getByRole('button', { name: 'Delete passkey', exact: true }).click();
		await expect(page).toHaveURL(/\/login/);
		await expect(page.getByText('Session ended')).toBeVisible();
	} finally {
		await inst.stop();
	}
});

test('console recovery link registers a replacement passkey', async ({ browser }) => {
	const { inst } = await cloneSeededHashi('recovery-link');
	try {
		const out = execFileSync(inst.bin, ['admin', 'recover'], {
			env: { ...process.env, HASHI_DATA_DIR: inst.dir, HASHI_MASTER_KEY_FILE: inst.keyFile }
		}).toString();
		const token = /#(\S+)/.exec(out)?.[1];
		expect(token).toBeTruthy();
		const page = await (await browser.newContext()).newPage();
		await virtualAuthenticator(page);
		await page.goto(`${inst.baseURL}/login/recover#${token}`);
		await expect(page).toHaveURL(/\/login\/recover$/); // token removed from the address bar
		await page.getByLabel('Passkey name').fill('Recovered');
		await page.getByRole('button', { name: 'Create passkey' }).click();
		await expect(page.getByText('Passkey registered.')).toBeVisible();
		await page.getByRole('button', { name: 'Back to sign in' }).click();
		await page.getByRole('button', { name: 'Sign in with a passkey' }).click();
		await expect(page).toHaveURL(/\/overview$/);
		// The link works once.
		const again = await page.request.post(`${inst.baseURL}/api/auth/recover`, { data: { token } });
		expect(again.status()).toBe(403);
	} finally {
		await inst.stop();
	}
});
