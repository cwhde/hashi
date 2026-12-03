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
| 216 | function | reported | Traefik, monitoring | Guards so it stays quantum-safe: Hashi's Traefik config lists only post-quantum key exchange (`X25519MLKEM768`) and TLS 1.3, with a test that keeps it so; a monitor check that alerts when a public site stops negotiating ML-KEM (Go reports it per connection, `ConnectionState.CurveID`, so it's cheap). Today Traefik runs its defaults, which let classical clients in. | 2026-12-03 |
| 217 | function | reported | everywhere | Start testing post-quantum behaviour: how does Hashi answer a client that offers no post-quantum key exchange? It shouldn't serve it. Details below. | 2026-12-03 |
| 218 | later | reported | Services | System services (Hashi, CAPTCHA challenge): the owner wants to decide for these too whether they show on the app dashboard, are monitored and get an internal DNS rewrite. Today the whole options block is locked on system services (all three off). | 2026-12-03 |
| 219 | function | reported | Services, AdGuard | OpenWrt router service has "Internal DNS rewrite" on, but no rewrite is ever made, and nothing says why. Cause: a rewrite answers with the internal Traefik of the host the upstream sits behind; the router's address is in no host's subnets or internal addresses (the home host lists only one /24 of the home network), so the service is skipped silently. Data fixed 2026-12-03 (home host's subnets widened to the whole home network, set through the API: a host behind a router has no subnets field in the UI). Left: a subnets field for hosts behind a router. | 2026-12-03 |
| 220 | visual | reported | Top bar | Top-right items take too much space. Vault state down to its icon; search smaller. Room for the lockdown icon (06 §19). | 2026-12-03 |

## Details

### 217: post-quantum tests and known gaps

Tests to write (`TestInvariant_23_*`, README invariant 23), each one a client that offers only classical schemes, expecting a refusal:

- public 443 and every other TLS entry point Hashi's Traefik serves (today Go's default list lets classical clients in);
- Hashi's own admin, public-apps and status ports, and the Pulse agent's connection to Hashi;
- SSH from Hashi to its hosts: Hashi's client must offer only post-quantum key exchange and fail against a classical-only server.

Gaps and decisions:

- Outbound TLS to systems Hashi doesn't run (provider APIs, SMTP, AdGuard, monitor checks): strong preference, not a
  refusal (invariant 23). Go already offers `X25519MLKEM768` first; what's missing is recording what each connection got
  and a quiet mark where it fell back, e.g. a small "no PQC" on that row of the Connections page. No banner, no warning.
- Services have "Minimum TLS version for visitors" (service, Routing tab, More options: Default / TLS 1.2 / TLS 1.3).
  Default is Traefik's, which takes TLS 1.2; TLS 1.2 has no ML-KEM. The option goes, TLS 1.3 for all (with 216).
- Refusing classical clients on public 443 also cuts out old clients that aren't browsers (old curl/OpenSSL, apps,
  agents that talk to services through Traefik). Find out which ones before switching, using the access log.
- Certificates (ACME, ECDSA) and passkeys (WebAuthn, ES256/Ed25519) have no post-quantum option browsers and
  authenticators accept yet. Both only prove identity at the moment of connecting; recorded traffic is protected by the
  key exchange, so they matter less than 216 and 217.
