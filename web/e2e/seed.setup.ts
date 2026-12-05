import { expect, test } from '@playwright/test';
import { writeFileSync } from 'node:fs';
import {
	attachFailureDump,
	seedStatePath,
	startHashi,
	virtualAuthenticator,
	type StoredCredential
} from './harness';

attachFailureDump();

// S1–S6 setup wizard gate: walks through every setup step once, verifies passkey sign-in and bootstrap lockdown,
// then snapshots the migrated/configured data dir and passkey credential so all feature specs clone it in parallel.
test('setup wizard end-to-end and seed snapshot', async ({ page, request }) => {
	test.setTimeout(120_000);
	const inst = await startHashi('seed');
	try {
		const auth = await virtualAuthenticator(page);
		await page.goto(inst.baseURL);
		await expect(page).toHaveURL(/\/setup$/);

		// Step 1: bootstrap login.
		await page.getByLabel('Username').fill(inst.username!);
		await page.getByLabel('Password').fill(inst.password!);
		await page.getByRole('button', { name: 'Sign in' }).click();

		// Step 2: base settings.
		await expect(page.getByRole('heading', { name: 'Base settings' })).toBeVisible();
		await page.getByLabel('Root domain').fill('example.net');
		await page.getByLabel('Admin domain').fill('hashi.example.net');
		await page.getByRole('button', { name: 'Save and continue' }).click();

		// Step 3: DNS provider against the recorded Hetzner fixtures. A bad token stores nothing and says why.
		await expect(page.getByRole('heading', { name: 'DNS provider' })).toBeVisible();
		await page.getByLabel('API token').fill('not-a-token');
		await page.getByRole('button', { name: 'Verify token' }).click();
		await expect(page.getByRole('alert')).toContainText('token');
		await page.getByLabel('API token').fill('replay-token');
		await page.getByRole('button', { name: 'Verify token' }).click();
		await expect(page.getByText('Select zone')).toBeVisible();
		await page.getByRole('radio', { name: 'example.com' }).check();
		await page.getByRole('button', { name: 'Use this zone' }).click();
		await expect(page.getByText('58 records', { exact: false }).first()).toBeVisible();
		await expect(page.getByRole('alert')).toHaveCount(0);
		await expect(page.getByRole('radiogroup', { name: 'Decision for @ NS' })).toHaveCount(0);
		await expect(page.getByRole('radiogroup', { name: 'Decision for @ SOA' })).toHaveCount(0);
		const svc1 = page.getByRole('radiogroup', { name: 'Decision for svc1 A' });
		await expect(svc1.getByRole('radio', { name: 'Leave' })).toHaveAttribute(
			'aria-checked',
			'true'
		);
		await svc1.getByRole('radio', { name: 'Import' }).click();
		await page
			.getByRole('radiogroup', { name: 'Decision for svc2 CNAME' })
			.getByRole('radio', { name: 'Remove' })
			.click();
		await expect(page.getByText('1 to import · 1 to remove')).toBeVisible();
		// Optional write test (invariant 4): the plan is shown first; only "Approve and run" writes.
		await page.getByRole('button', { name: 'Plan write test' }).click();
		await expect(page.getByText('Test write access to example.com')).toBeVisible();
		await expect(page.getByText('· 2 changes', { exact: false })).toBeVisible();
		await page.getByRole('button', { name: 'Approve and run' }).click();
		await expect(page.getByText('Write access confirmed', { exact: true })).toBeVisible();
		await page.getByRole('button', { name: 'Save and continue' }).click();

		// Certificates can only be proven for names inside the managed zone (03 §5.3), so the root domain moves into it.
		await expect(page.getByRole('heading', { name: 'Certificates' })).toBeVisible();
		await page.getByRole('button', { name: 'Base settings' }).click();
		await page.getByLabel('Root domain').fill('example.com');
		// A name a level deeper, so step 7 needs the extra wildcard *.hashi.example.com (03 §5.3).
		await page.getByLabel('Admin domain').fill('dev.hashi.example.com');
		await page.getByRole('button', { name: 'Save and continue' }).click();

		// Step 4: certificate authority (dev build: a local CA; the DNS-01 values go through the fake zone).
		await expect(page.getByRole('heading', { name: 'Certificates' })).toBeVisible();
		await page.getByLabel('Google Trust Services').check();
		await page.getByLabel('Contact email').fill('admin@example.com');
		await page.getByLabel('EAB key ID').fill('kid-e2e');
		await expect(page.getByRole('button', { name: 'Register account' })).toBeDisabled(); // HMAC missing
		await page.getByLabel('EAB HMAC key').fill('ZTJlLWhtYWMta2V5');
		await page.getByRole('button', { name: 'Register account' }).click();
		await expect(page.getByText('Registered (Google Trust Services)')).toBeVisible();
		await page.getByRole('button', { name: 'Issue certificate' }).click();
		await expect(page.getByText('Issued', { exact: true })).toBeVisible();
		await expect(page.getByText('*.example.com', { exact: false }).first()).toBeVisible();
		await page.getByRole('button', { name: 'Continue' }).click();

		// Step 5: Traefik host (dev build: an in-memory Debian 13 host). Key shown, compared, pinned; checks; takeover; install.
		await expect(page.getByRole('heading', { name: 'Connect a Traefik host' })).toBeVisible();
		await page.getByRole('radio', { name: 'Manual setup' }).check();
		await expect(page.getByTestId('hashi-public-key')).toContainText('ssh-ed25519 ');
		await page.getByLabel('Host or IP').fill('192.0.2.10');
		await page.getByRole('button', { name: 'Scan host key' }).click();
		await expect(page.getByTestId('host-key')).toContainText('SHA256:');
		await expect(page.getByText('ssh_host_ed25519_key.pub')).toBeVisible(); // the file for the shown key type
		await page.getByRole('button', { name: 'Reject' }).click();
		await expect(page.getByRole('alert')).toContainText('Host key mismatch');
		await page.getByRole('button', { name: 'Scan host key' }).click();
		await page.getByRole('button', { name: 'Trust & pin' }).click();
		const checks = page.getByRole('list', { name: 'Checks' });
		await expect(checks).toContainText('Debian GNU/Linux 13');
		await expect(checks).toContainText('No existing Traefik');
		await expect(page.getByRole('button', { name: 'Continue' })).toBeDisabled();
		await page.getByLabel(/Allow Hashi to manage Traefik/).check();
		await page.getByRole('button', { name: 'Confirm', exact: true }).click();
		await page.getByRole('button', { name: 'Plan install' }).click();
		await expect(page.getByRole('heading', { name: 'Traefik on edge' })).toBeVisible();
		await expect(page.getByText('traefik binary')).toBeVisible();
		await page.getByRole('button', { name: 'Approve and run' }).click();
		await expect(page.getByText('Installed', { exact: true })).toBeVisible();
		await expect(page.getByText(/\d+ certificates?/)).toBeVisible();
		await page.getByRole('button', { name: 'Continue' }).click();

		// Step 6: the firewall host (fake answering the captured probe): key compared and pinned, validation only reads, the
		// first apply is a high-risk plan under the rescue timer.
		await expect(page.getByRole('heading', { name: 'Connect a firewall host' })).toBeVisible();
		await page.getByLabel('Name').fill('edge-a');
		await page.getByLabel('SSH address').fill('198.18.3.1');
		await page.getByLabel('Password', { exact: true }).fill('once');
		await page.getByRole('button', { name: 'Scan host key' }).click();
		await page.getByRole('button', { name: 'Trust & pin key' }).click();
		// Start over works before the host is confirmed; the second try keeps going.
		await page.getByRole('button', { name: 'Use different host' }).click();
		await page.getByLabel('Name').fill('edge-a');
		await page.getByLabel('SSH address').fill('198.18.3.1');
		await page.getByRole('radio', { name: 'Manual setup' }).check();
		await page.getByRole('button', { name: 'Scan host key' }).click();
		await page.getByRole('button', { name: 'Trust & pin key' }).click();
		const fwChecks = page.getByRole('list', { name: 'Checks' });
		await expect(fwChecks).toContainText('nftables 1.1.3');
		await expect(fwChecks).toContainText('NetBird 0.81.3');
		await page.getByLabel('NetBird', { exact: true }).click();
		await page.getByRole('option', { name: 'Subnet router' }).click();
		await page.getByRole('button', { name: 'Save', exact: true }).click();
		// Saved: nothing differs any more, so Save is off again (bug 104), and the choice stays.
		await expect(page.getByRole('button', { name: 'Save', exact: true })).toBeDisabled();
		await expect(page.getByLabel('NetBird', { exact: true })).toContainText('Subnet router');
		await page.getByLabel(/Allow Hashi to manage the firewall/).check();
		await page.getByRole('button', { name: 'Confirm', exact: true }).click();
		await page.getByRole('button', { name: 'Plan initial apply' }).click();
		await expect(page.getByRole('heading', { name: 'Firewall on edge-a' })).toBeVisible();
		await page.getByRole('button', { name: 'Approve and run' }).click();
		await expect(page.getByText(/rescue timer off/)).toBeVisible();
		await page.getByRole('button', { name: 'Continue' }).click();

		// Step 7: the Hashi admin service; its deeper name re-issues the certificate first, then the plan is shown.
		await expect(page.getByRole('heading', { name: 'Publish Hashi' })).toBeVisible();
		await page.getByRole('button', { name: 'Prepare' }).click();
		await expect(
			page.getByText(/Certificate: Applied · issued example.com · 3 names/)
		).toBeVisible();
		await expect(page.getByText('10-hashi-http-services.yml')).toBeVisible();
		await page.getByRole('button', { name: 'Approve and run' }).click();
		await expect(page.getByRole('heading', { name: 'Firewall on edge-a' })).toBeVisible();
		await expect(page.getByRole('button', { name: 'Continue' })).toBeDisabled();
		await page.getByRole('button', { name: 'Approve and run' }).click();
		await expect(page.getByText('Serving dev.hashi.example.com over HTTPS')).toBeVisible();
		await page.getByRole('button', { name: 'Continue' }).click();

		// Step 8: HTTPS proof via route.fetch so navigation never discards the response body.
		await expect(page.getByRole('heading', { name: 'Open Hashi over HTTPS' })).toBeVisible();
		await page.route('https://dev.hashi.example.com/**', (route) => route.fulfill({ status: 204 }));
		let link = '';
		await page.route('**/api/setup/https/start', async (route) => {
			const res = await route.fetch();
			link = ((await res.json()) as { url: string }).url;
			await route.fulfill({ response: res });
		});
		await page.getByRole('button', { name: 'Open https://dev.hashi.example.com' }).click();
		await expect.poll(() => link).not.toBe('');
		await page.unroute('**/api/setup/https/start');
		expect(link).toMatch(/^https:\/\/dev\.hashi\.example\.com\/setup#https=/);
		const nonce = link.split('#https=')[1];
		const edge = {
			Host: 'dev.hashi.example.com',
			'X-Forwarded-Proto': 'https',
			'X-Forwarded-For': '127.0.0.1'
		};
		const proof = `${inst.baseURL}/api/setup/https/proof`;
		expect((await request.post(proof, { headers: edge, data: { nonce } })).status()).toBe(403);
		const ok = await request.post(proof, {
			headers: { ...edge, 'X-Hashi-Edge': 'dev-edge-token' },
			data: { nonce }
		});
		expect(ok.status()).toBe(200);
		await page.goto(`${inst.baseURL}/services`);
		await expect(page.getByRole('link', { name: /Hashi\s*system/ })).toBeVisible();
		await expect(page.getByRole('link', { name: 'DNS' })).toHaveCount(0);
		await page.goto(`${inst.baseURL}/setup`);

		// Step 9: passkey, then recovery key with its checksum group.
		await expect(page.getByRole('heading', { name: 'Passkey and recovery key' })).toBeVisible();
		await page.getByLabel('Name').fill('E2E authenticator');
		await page.getByRole('button', { name: 'Create passkey' }).click();
		await expect(page.getByText('1 passkey registered')).toBeVisible();
		await page.getByRole('button', { name: 'Show recovery key' }).click();
		const recoveryKey = (await page.getByTestId('recovery-key').textContent())?.trim() ?? '';
		expect(recoveryKey.split('-')).toHaveLength(14);
		await page.getByLabel('Last group').fill('ZZZZ');
		await page.getByRole('button', { name: 'Verify' }).click();
		await expect(page.getByRole('alert')).toContainText('last group');
		await page.getByLabel('Last group').fill(recoveryKey.split('-').at(-1) ?? '');
		await page.getByRole('button', { name: 'Verify' }).click();

		// Step 10 & Step 11.
		await expect(page.getByRole('heading', { name: 'Optional integrations' })).toBeVisible();
		await page.getByRole('button', { name: 'Continue' }).click();
		await expect(page.getByRole('heading', { name: 'Finish setup' })).toBeVisible();
		await page.getByRole('button', { name: 'Finish setup' }).click();
		await expect(page).toHaveURL(/\/login$/);

		// Passkey sign-in + Activity log + bootstrap disabled after setup.
		await page.getByRole('button', { name: 'Sign in with a passkey' }).click();
		await expect(page).toHaveURL(/\/overview$/);
		await expect(page.getByRole('heading', { name: 'Overview' })).toBeVisible();
		await page.getByRole('link', { name: 'Activity', exact: true }).first().click();
		await expect(page.getByRole('cell', { name: 'Setup finished' })).toBeVisible();
		await expect(page.getByRole('cell', { name: 'Signed in with a passkey' })).toBeVisible();

		const res = await page.request.post(`${inst.baseURL}/api/auth/bootstrap/login`, {
			data: { username: inst.username, password: inst.password } // hashi:allow-secret-pattern (runtime value)
		});
		expect(res.status()).toBe(403);

		// Export passkey credentials from the virtual authenticator, stop Hashi cleanly (checkpoints SQLite WAL),
		// and write the snapshot manifest for parallel feature specs.
		const { credentials } = (await auth.cdp.send('WebAuthn.getCredentials', {
			authenticatorId: auth.authenticatorId
		})) as { credentials: StoredCredential[] };
		expect(credentials.length).toBeGreaterThan(0);

		await inst.stop(false);
		writeFileSync(
			seedStatePath,
			JSON.stringify({
				bin: inst.bin,
				seedDir: inst.dir,
				recoveryKey,
				username: inst.username,
				password: inst.password, // hashi:allow-secret-pattern (runtime value)
				credentials
			})
		);
	} catch (err) {
		await inst.stop(true);
		throw err;
	}
});
