import { expect, test, type CDPSession, type Page } from '@playwright/test';
import { execFileSync, spawn, type ChildProcess } from 'node:child_process';
import {
	cpSync,
	createWriteStream,
	existsSync,
	mkdtempSync,
	openSync,
	readFileSync,
	rmSync,
	writeFileSync
} from 'node:fs';
import { createServer } from 'node:net';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';

export const seedStatePath = resolve(import.meta.dirname, '.seed-state.json');

export type StoredCredential = {
	credentialId: string;
	isResidentCredential: boolean;
	rpId?: string;
	privateKey: string;
	userHandle?: string;
	signCount: number;
};

export type SeedState = {
	bin: string;
	seedDir: string;
	recoveryKey: string;
	username: string;
	password: string;
	credentials: StoredCredential[];
};

export type HashiInstance = {
	name: string;
	baseURL: string;
	appsURL: string;
	statusURL: string;
	bin: string;
	dir: string;
	keyFile: string;
	logPath: string;
	args: string[];
	env: Record<string, string>;
	pid: number;
	username?: string;
	password?: string;
	restart(): Promise<void>;
	stop(removeDir?: boolean): Promise<void>;
};

function freePort(): Promise<number> {
	return new Promise((ok, fail) => {
		const s = createServer();
		s.listen(0, '127.0.0.1', () => {
			const a = s.address();
			s.close(() => (a && typeof a === 'object' ? ok(a.port) : fail(new Error('no port'))));
		});
	});
}

async function waitExit(pid: number) {
	try {
		process.kill(pid, 'SIGTERM');
	} catch {
		return;
	}
	for (let i = 0; i < 100; i++) {
		try {
			process.kill(pid, 0);
		} catch {
			return;
		}
		await new Promise((r) => setTimeout(r, 100));
	}
	try {
		process.kill(pid, 'SIGKILL');
	} catch {
		// already gone
	}
}

async function waitReady(baseURL: string, proc?: ChildProcess) {
	for (let i = 0; i < 100; i++) {
		if (proc && proc.exitCode !== null) {
			throw new Error(`hashi exited early with code ${proc.exitCode}`);
		}
		if ((await fetch(`${baseURL}/readyz`).catch(() => null))?.ok) return;
		await new Promise((r) => setTimeout(r, 100));
	}
	throw new Error(`Hashi did not become ready at ${baseURL}/readyz`);
}

/** Starts a fresh or cloned Hashi dev instance on isolated random ports. */
export async function startHashi(name: string, cloneFromDir?: string): Promise<HashiInstance> {
	const bin = resolve(import.meta.dirname, '../../bin/hashi-e2e');
	const dir = mkdtempSync(join(tmpdir(), `hashi-e2e-${name}-`));
	const keyFile = join(dir, 'master.key');
	if (cloneFromDir) {
		cpSync(cloneFromDir, dir, {
			recursive: true,
			filter: (src) => !src.endsWith('-wal') && !src.endsWith('-shm')
		});
	} else {
		writeFileSync(keyFile, execFileSync(bin, ['keygen']), { mode: 0o600 });
	}

	const port = await freePort();
	const baseURL = `http://localhost:${port}`;
	const appsURL = `http://localhost:${await freePort()}`;
	const statusURL = `http://localhost:${await freePort()}`;
	const args = [
		'-data-dir',
		dir,
		'-admin-addr',
		`127.0.0.1:${port}`,
		'-public-apps-addr',
		appsURL.replace('http://localhost', '127.0.0.1'),
		'-public-status-addr',
		statusURL.replace('http://localhost', '127.0.0.1')
	];
	const env: Record<string, string> = {
		HASHI_MASTER_KEY_FILE: keyFile,
		HASHI_DEV_WEBAUTHN_ORIGIN: baseURL,
		HASHI_DEV_DNS_FIXTURES: resolve(import.meta.dirname, '../../testdata/contracts/hetzner')
	};
	const logPath = resolve(import.meta.dirname, `.hashi-${name}.log`);
	const proc = spawn(bin, args, { env: { ...process.env, ...env } });
	const log = createWriteStream(logPath, { flags: 'w' });
	proc.stdout.pipe(log);
	proc.stderr.pipe(log);

	let username: string | undefined;
	let password: string | undefined;
	if (!cloneFromDir) {
		let out = '';
		const creds = await new Promise<{ username: string; password: string }>((ok, fail) => {
			const timer = setTimeout(
				() => fail(new Error(`no bootstrap block within 15 s:\n${out}`)),
				15_000
			);
			proc.stdout.on('data', (b: Buffer) => {
				out += b.toString();
				const m = /username: (\S+)\n\s+password: (\S+)/.exec(out); // hashi:allow-secret-pattern (parses the log block)
				if (m?.[1] && m[2]) {
					clearTimeout(timer);
					ok({ username: m[1], password: m[2] });
				}
			});
			proc.on('exit', (code) => fail(new Error(`hashi exited with ${code}:\n${out}`)));
		});
		username = creds.username;
		password = creds.password; // hashi:allow-secret-pattern (runtime value)
	}
	await waitReady(baseURL, proc);

	const inst: HashiInstance = {
		name,
		baseURL,
		appsURL,
		statusURL,
		bin,
		dir,
		keyFile,
		logPath,
		args,
		env,
		pid: proc.pid!,
		username,
		password,
		async restart() {
			await waitExit(inst.pid);
			const fd = openSync(logPath, 'a');
			const next = spawn(bin, args, {
				env: { ...process.env, ...env },
				stdio: ['ignore', fd, fd]
			});
			inst.pid = next.pid!;
			await waitReady(baseURL, next);
		},
		async stop(removeDir = true) {
			await waitExit(inst.pid);
			if (removeDir && existsSync(dir)) {
				rmSync(dir, { recursive: true, force: true });
			}
		}
	};
	return inst;
}

export function loadSeedState(): SeedState {
	return JSON.parse(readFileSync(seedStatePath, 'utf8')) as SeedState;
}

/** Starts an isolated Hashi instance cloned from the post-setup seed snapshot. */
export async function cloneSeededHashi(
	name: string
): Promise<{ inst: HashiInstance; seed: SeedState }> {
	const seed = loadSeedState();
	const inst = await startHashi(name, seed.seedDir);
	return { inst, seed };
}

export async function virtualAuthenticator(
	page: Page,
	transport: 'internal' | 'usb' = 'internal'
): Promise<{ cdp: CDPSession; authenticatorId: string; remove: () => Promise<void> }> {
	const cdp = await page.context().newCDPSession(page);
	await cdp.send('WebAuthn.enable');
	const { authenticatorId } = await cdp.send('WebAuthn.addVirtualAuthenticator', {
		options: {
			protocol: 'ctap2',
			transport,
			hasResidentKey: true,
			hasUserVerification: true,
			isUserVerified: true,
			automaticPresenceSimulation: true,
			hasPrf: true
		}
	});
	return {
		cdp,
		authenticatorId,
		remove: async () => {
			await cdp.send('WebAuthn.removeVirtualAuthenticator', { authenticatorId });
		}
	};
}

/** Attaches the seeded passkey credential to page and signs into the cloned Hashi instance. */
export async function signInSeeded(page: Page, inst: HashiInstance, seed: SeedState) {
	const auth = await virtualAuthenticator(page, 'internal');
	for (const credential of seed.credentials) {
		await auth.cdp.send('WebAuthn.addCredential', {
			authenticatorId: auth.authenticatorId,
			credential
		});
	}
	await page.goto(inst.baseURL);
	await expect(page).toHaveURL(/\/login$/);
	await page.getByRole('button', { name: 'Sign in with a passkey' }).click();
	await expect(page).toHaveURL(/\/overview$/);
	return auth;
}

/** Prints URL + page text on failure (CI keeps no traces). */
export function attachFailureDump() {
	test.afterEach(async ({ page }, info) => {
		if (info.status === info.expectedStatus) return;
		const text = await page
			.locator('body')
			.innerText()
			.catch(() => '');
		console.log(`failed at ${page.url()}\n${text.slice(0, 2000)}`);
	});
}

/** Creates an HTTP service via UI and waits until saved. */
export async function createHttpService(
	page: Page,
	baseURL: string,
	opts: { name: string; domain: string; address: string; port: string }
) {
	await page.goto(`${baseURL}/services`);
	await page.getByRole('button', { name: 'Add service' }).click();
	await page.getByLabel('Name', { exact: true }).fill(opts.name);
	await page.getByLabel('Public domain').fill(opts.domain);
	await page.getByLabel('Address').fill(opts.address);
	await page.getByLabel('Port').fill(opts.port);
	await page.getByRole('button', { name: 'Save and publish' }).click();
	await expect(page.getByRole('status')).toContainText('Saved');
}

/** Creates a behind-router firewall host on Connections. */
export async function createBehindRouterHost(page: Page, baseURL: string, name: string) {
	await page.goto(`${baseURL}/connections`);
	await page.getByRole('button', { name: 'Add connection' }).click();
	await page.getByRole('menuitem', { name: 'Firewall host' }).click();
	await page.getByLabel('Name').fill(name);
	await page.getByLabel('Firewall', { exact: true }).click();
	await page.getByRole('option', { name: 'External NAT' }).click();
	await page.getByLabel('Public address').fill('198.51.100.40');
	await page.getByLabel('Entry host').click();
	await page.getByRole('option', { name: 'edge-a' }).click();
	await page.getByLabel('Traefik IP').fill('10.33.0.10');
	await page.getByLabel('Subnets', { exact: true }).fill('10.33.0.0/24');
	await page.getByRole('button', { name: 'Save' }).click();
	await expect(page.locator('#entry')).toContainText('edge-a');
	await expect(page.getByText('via.edge-a')).toBeVisible();
}
