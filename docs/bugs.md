# Bugs

Known bugs and rough edges we are not fixing right now. Bugs that block the current slice's gate don't wait here: they
are fixed in the slice (`.claude/skills/debug`). No real names, addresses or tokens: the repo is public.

How an entry works:

- Write it down rough straight away, in the reporter's words. A rough note is enough; nobody has to reproduce it first.
- Fill in the steps to reproduce when we pick it up. A fix still starts with a reproduction (CLAUDE.md).
- `Kind`: **function** (something does the wrong thing), **visual** (looks or feels wrong, works), **later** (missing
  polish, not wrong).
- `Status`: **reported** → **reproduced** → remove the entry in the commit that fixes it (git keeps the history).

Entries with more to say have a section under **Details** below the table, by number.

All open entries are planned into the 0.13 bug round (slices 13.1 onwards in `docs/progress.md`). UI fixes follow `docs/spec/10c-ui-rules.md`.

| # | Kind | Status | Where | What | Reported |
| --- | --- | --- | --- | --- | --- |
| 190 | function | mitigated | CI | `internal/app` took 420–600 s in CI (39 tests one after another, 121 s alone under `-race`); `make test` and CI allow 20 minutes. Tried 2026-11-25: running them four at a time made it 63 s locally and passed `make check`, but on CI (run 1353, the go, e2e and integration jobs share one host) instances missed the 30 s start limit, so it went back to one at a time. A fix needs instances that start fast under load, or the CI jobs not sharing one host. | 2026-11-23 |
| 215 | function | blocked | SSH login | Hashi's SSH login key is classical. Wants a quantum-safe key. Blocked: Debian 13's OpenSSH (10.0, backports 10.3) doesn't take these keys (testing has 10.6), and Go's SSH library uses a different ML-DSA key type than OpenSSH. Low cost to wait: the public half sits only on the hosts, behind closed SSH ports. The key exchange is post-quantum since v1.4.0. | 2026-12-03 |
| 221 | function | reported | Hashi, Traefik | Hashi's own ports (admin, public apps, status) speak plain HTTP; Traefik reaches them over the LAN, and the home Traefik across NetBird (WireGuard, classical, owner waits for NetBird's post-quantum release). Not post-quantum on that hop (invariant 23). Certificates (ACME, ECDSA) and passkeys have no post-quantum option browsers accept yet; they only prove identity at connect time, so they matter less. | 2026-12-03 |
| 222 | function | mitigated | Laptop git, Gitea | Since v1.4.0 the public TLS refuses classical-only clients. macOS git (Apple's and Homebrew's) uses curl with LibreSSL 3.3.6, which has no ML-KEM, so HTTPS push/fetch from the laptop fails. Workaround: the laptop pushes over SSH (port 222, Gitea's built-in server, post-quantum only via `SSH_SERVER_KEY_EXCHANGES`). HTTPS from macOS git stays refused until Apple's curl gets ML-KEM. | 2026-12-03 |
| 226 | function | blocked | Certificates | Certificates aren't post-quantum: no public CA issues ML-DSA TLS certificates yet. Since 2026-12-05 certificate and ACME account keys are P-384 (NSA advisory 2026-12-02); P-256 certificates renew and the P-256 account key is changed at the CA by themselves. Move to ML-DSA once the CA offers it. | 2026-12-05 |
