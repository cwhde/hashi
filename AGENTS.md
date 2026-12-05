# Hashi

Single-user homelab edge control plane: Hetzner DNS, Traefik, Linux firewall hosts (nftables + NetBird),
AdGuard rewrites, monitoring, public status/app pages, edge SSO, IP sets + rule sets, abuse engine, Pulse agent.
Go backend + embedded SvelteKit SPA + SQLite, one container. Pulse agent in `agents/pulse` (Go).

## Where things are

- Spec: `docs/spec/README.md` (index + invariants). Read only the area file you work on. UI pages follow
  `docs/spec/10b-ui-system.md` and `docs/spec/10c-ui-rules.md`; approved mocks live under `web/src/routes/design/`.
- Status & log: `docs/progress.md` — read it when you need current context, update it after meaningful releases/changes.
- Known bugs we aren't fixing yet: `docs/bugs.md`. When the user reports one, add it there rough, don't fix it unasked.
- Decisions: `docs/adr/`. `docs/archive/` is historical input only — never read it for implementation.
- Real infrastructure facts: `CLAUDE.local.md` or `AGENTS.local.md` (gitignored, not in the public repo).

## Commands

- `make check` — fast local check (fmt, golangci-lint, cached non-race Go unit tests, web lint/types/tests, generated-code diff).
- `make test` — cached Go unit + contract tests (no `-race`, runs in seconds). Iterate with `go test ./internal/<pkg>` while editing.
- `make test-race` — full Go tests with `-race` (CI runs this automatically; run locally only when investigating concurrency).
- `make generate` — after editing `api/openapi.yaml` or any `.sql` query.
- `make test-integration` — container-based tests (Traefik, sshd, Pebble, AdGuard).
- `make test-e2e` — Playwright tests against a `-tags dev` binary (you can run a single spec file with `cd web && pnpm exec playwright test e2e/<file>.spec.ts`).
- `make contract-capture PROVIDER=x` — record real API responses (read-only) into `testdata/contracts/`.
- `make dev` — backend + Vite dev server with fake providers.
- `make deploy ENV=prod TAG=<tag>` / `make rollback ENV=prod` / `make smoke ENV=prod`.

## How we work

- **Local first, fast iteration:** Run targeted tests (`go test ./internal/<pkg>`, single Playwright spec, etc.) while iterating, then `make check` once before pushing. Don't re-run the entire suite on every small edit. The Stop hook (`verify_gate.py`) runs only fast scoped checks on dirty files.
- **No invented interfaces:** Never write an external adapter, CLI invocation, or file format from memory. Capture it from the real system first (`testdata/contracts/`), or stop and ask.
- **Bug fix discipline:** Reproduce first (failing test or recorded real failure). Two failed attempts on the same failure → stop, record hypothesis + evidence under "Blocked" in `docs/progress.md`, and ask.
- **Reviews:** Check the diff against the spec's acceptance criteria, skip style, max 10 findings. Unreproduced findings go to "Unverified", not into code. Never start an audit series.
- **Commits & pushes:** Conventional commits; migrations ship with the model change; OpenAPI and generated clients ship together. Group fixes into one push; never push just to see if it compiles. Small fixes and docs go straight to `main`; larger feature slices use coherent PRs (~1,500 hand-written lines guide).
- **Releases & deploys:** `pulse.ReleaseTag` is injected automatically from the `v*` tag via `-ldflags` during release builds — **no manual `chore(release)` bump commit is needed**. Push code to `main`, then tag & push `vX.Y.Z`. `release.yml` gates image/Pulse publishing on full CI passing.
- **Follow explicit user intent:** If the user explicitly asks you to push, release, deploy, or apply a specific change in their prompt, **do it directly without asking for confirmation again**. Only ask before deploying or mutating production when the user has *not* already requested it.
- **Spec changes:** If implementation reveals the spec is wrong, update the spec in a `docs(spec):` commit with the reason.

## Skills

- Project skills in `.agents/skills/` (symlinked at `.claude/skills/`): `slice`, `contract-capture`, `review`, `debug`, `infra-safety`, `deploy`.
- Plugins enabled: `frontend-design` (for UI pages/components within `docs/spec/10-ui.md` tokens) and `superpowers`.

## Safety

- **Public repo:** No tokens, real hostnames/IPs, production configs, or unsanitized fixtures in commits.
  `secret_guard.py` reads gitignored `testdata/contracts/denylist.txt`; install git hooks in fresh checkouts with
  `python3 tools/agent-hooks/secret_guard.py install`.
- **Production hosts:** Read-only commands (including `pct exec <id> -- docker ps/logs/cat/...`) run freely.
  Destructive/mutating remote commands (firewall/nft edits, service restarts, host reboots, package installs, container stops/restarts) require explicit user approval in the session (`infra_guard.py` guards these). Never flush foreign iptables/nft chains, never touch NetBird rules, and never reboot Proxmox hosts without approval.
- **Invariants:** Hashi's safety invariants (`docs/spec/README.md`, `TestInvariant_*`) must never be weakened or skipped.

## Code

- **Crypto:** Post-quantum only (`docs/spec/README.md` invariant 23). Never add a classical-only key exchange or signature or a quiet fallback to one; outside-world gaps go into `docs/bugs.md`.
- **Go:** stdlib-first, `log/slog` with the redacting handler, secrets only as `secrets.Value`, errors wrapped with context, no global state except `internal/app` wiring. Renderers marshal structs; never string-template YAML or shell from user input.
- **Web:** Svelte 5 runes, shadcn-svelte/Bits UI only, semantic tokens only (no hex in components), API types from the generated client.
