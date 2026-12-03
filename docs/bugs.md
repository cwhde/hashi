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
| 214 | function | reported | Pulse updates | Update signing is Ed25519 only. Needs Ed25519 + ML-DSA, both required. Possible now; matters most, since updates run as root on every host. Needs a new signing key (keychain + Gitea secret, owner's OK) and one transition release, because today's agents only know Ed25519. | 2026-12-03 |
| 215 | function | blocked | SSH login | Hashi's SSH login key is classical. Wants a quantum-safe key. Blocked: Debian 13's OpenSSH (10.0, backports 10.3) doesn't take these keys (testing has 10.6), and Go's SSH library uses a different ML-DSA key type than OpenSSH. Low cost to wait: the public half sits only on the hosts, behind closed SSH ports. The key exchange is a separate question (part of 217). | 2026-12-03 |
| 216 | later | reported | Traefik, monitoring | Guards so it stays quantum-safe: a test that Hashi's Traefik config never limits the key-exchange list; a monitor check that alerts when a public site stops negotiating ML-KEM (Go reports it per connection, `ConnectionState.CurveID`, so it's cheap). | 2026-12-03 |
| 217 | function | reported | everywhere | Start testing post-quantum behaviour: how does Hashi answer a client that offers no post-quantum key exchange? It shouldn't serve it. Details below. | 2026-12-03 |

## Details

### 217: post-quantum tests and known gaps

Tests to write (README principle 8), each one a client that offers only classical schemes, expecting a refusal:

- public 443 and every other TLS entry point Hashi's Traefik serves (today Go's default list lets classical clients in);
- Hashi's own admin, public-apps and status ports, and the Pulse agent's connection to Hashi;
- SSH from Hashi to its hosts: Hashi's client must offer only post-quantum key exchange and fail against a classical-only server.

Gaps seen while writing this down (not checked further):

- Hashi's outbound TLS (provider APIs, SMTP, AdGuard, monitor checks) uses Go's defaults, which fall back to classical
  key exchange when the other side has nothing better. Refusing there breaks reaching third parties, so it needs a
  decision per kind of connection.
- Services can be set to TLS 1.2 (`tlsMinVersion`); TLS 1.2 has no ML-KEM.
- Certificates (ACME, ECDSA) and passkeys (WebAuthn, ES256/Ed25519) have no post-quantum option browsers accept yet.
