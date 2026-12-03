# Environment

Facts about the real infrastructure that shape the implementation, from the read-only survey on 2026-10-27.
Concrete hostnames, addresses and paths are in `CLAUDE.local.md` (gitignored).

## Topology today

| Role | Instance | Notes |
| --- | --- | --- |
| Edge host A (VPS) | Proxmox, public IP, NetBird | Managed firewall host. All public traffic enters here. Runs a cron-driven firewall script today. |
| Edge host B (home) | Proxmox behind a home NAT router | No host firewall. NetBird runs on the home **router** (routing peer for the home LAN), not on the host. Public traffic for its services is routed via host A (`on.B → via.A`); host A reaches B's LAN through that NetBird network route. |
| Reverse proxy A | Traefik v3.7 in Docker on a dedicated LXC (host network) | Today configured by Pangolin's HTTP provider + Pangolin's badger auth plugin. |
| Reverse proxy B | Traefik v3.7 native on an Alpine LXC (OpenRC) | Same static config as A, also pulls routes from Pangolin. |
| Internal DNS | Two AdGuard Home instances | One is the adguardhome-sync **origin**, the other a replica (sync every 10 min). |
| Docker host | LXC on host A, compose projects managed by Arcane | Runs V1 Hashi, Gatus, Pocket ID, NetBird server, Gitea + runners. Hashi deploys here. |
| IdP | Pocket ID (OIDC) | Candidate default edge-SSO provider. |

## What Hashi replaces

Everything below is retired once Hashi runs: V1 (DNS CNAMEs from a topology TXT record + Pangolin resources; Gatus
endpoint file), Gatus, Pangolin and both current Traefik instances (Hashi installs its own), adguardhome-sync, and the
host-A firewall script. Their current configuration is reference material only, not something Hashi adopts.

## External services

| Service | Use | Contract captured |
| --- | --- | --- |
| Hetzner Cloud API (zones, RRSets) | public DNS, one zone managed | read side 2026-10-28: `testdata/contracts/hetzner/` (`make contract-capture PROVIDER=hetzner`); writes 2026-10-28 with `_hashi-test` probe RRSets: `testdata/contracts/hetzner/write/` (`tools/contract-capture/hetzner_write.py`) |
| Traefik v3.7.16 (release binary, file provider, API) | reverse proxy on the edge LXCs | 2026-10-28 on a disposable Alpine LXC: `testdata/contracts/traefik/` (release checksums, `/api/rawdata`, cert reload, forward-auth fallback); 2026-11-11 in a throwaway local container: `traefik/traffic/` (Host header, client address headers, extra headers, timeouts, user middleware file); 2026-12-03 in a local container: `traefik/pq_tls/` (TLS 1.3 + `X25519MLKEM768` only: Go's default client gets ML-KEM, classical-only and TLS 1.2 clients are refused) |
| Edge host OS probe over SSH | Traefik/firewall host validation | 2026-10-28, Alpine 3.23, Debian 12 and 13, Fedora 44: `testdata/contracts/os/` |
| Google Trust Services ACME (EAB) | certificates | — |
| AdGuard Home ×2 (+ adguardhome-sync) | internal rewrites | 2026-10-31, rewrite API from local containers of both versions; real instances not yet read |
| Pocket ID | edge SSO | `testdata/contracts/oidc` (2.19.1) |
| MaxMind GeoLite2 | GeoIP (Pangolin already downloads Country) | Mirror archives read for real by `internal/geoip` integration test; MaxMind's own endpoint not captured (no key) |
| systemd timers, timeout (scripts) | schedules, runs | 2026-11-11 on the Debian dev target: `testdata/contracts/scripts/probe_debian13.txt` |
| nftables dynamic sets (host link) | bans, staging drain | 2026-11-02 on the Debian dev target: `testdata/contracts/nft/dynamic_sets.txt` |
| Blocklist feeds (Feodo, Spamhaus DROP/DROPv6, DShield, FireHOL Level 1) | feed IP sets | 2026-11-02, one GET each: `testdata/contracts/feeds/` |
| Gitea (`git.juzo.io`) | repo, act_runner CI, container registry | — |
| Asset source (any web server with a folder listing; the owner's is Caddy 2 browse since 2026-11-28, Apache 2 autoindex before) | public page icon, logos, background (07 §9) | 2026-11-20 and 2026-11-28 read-only: `testdata/contracts/assets/` |
| selfh.st icons via jsDelivr | app icon picker (07 §9.1) | 2026-11-20 read-only: `testdata/contracts/selfhst/` (index subset, file paths) |
| Dashboard apps' own pages | automatic app icons (07 §9.1) | 2026-11-20 read-only, 54 apps: `testdata/contracts/appicons/` |
| OpenWrt 25.12 (procd, uclient-fetch, sysupgrade keep lists) | Pulse agent on routers (08 §1, bug 21) | 2026-11-21 read-only on the owner's router: `testdata/contracts/openwrt/` |

## Constraints discovered

- Since v1.4.0 Hashi's SSH offers only `mlkem768x25519-sha256` (invariant 23): hosts with OpenSSH before 9.9 (Debian 12
  ships 9.2) are refused. The Debian 12 dev targets need Debian 13 before they can be used again.
- FireHOL Level 1 includes the bogons (`10.0.0.0/8`, `100.64.0.0/10`, `192.168.0.0/16` …); feeds never contribute private
  or reserved ranges (06 §8). Spamhaus's `.json` lists are JSON lines; the `.txt` lists are used instead.
- nft: `delete element` of a missing element fails the whole batch; `destroy element` does not; re-adding an element
  replaces its timeout (`testdata/contracts/nft/README.md` 7–9).
- Hetzner legacy DNS API is shut down; the Cloud API works with the existing project token.
- Hetzner RRSets carry `labels` (key/value) and a `protection.change` flag; records carry a `comment`; `ttl: null` means zone default.
- Hetzner Cloud DNS (captured 2026-10-28): RRSet `id` is `<name>/<TYPE>` with relative names (`@` for the apex); a zone can
  be read by id **or** by name (`GET /v1/zones/{name}` → 200); pagination is `meta.pagination` with `next_page: null` on the
  last page; rate limit 3600 requests per hour via `RateLimit-Limit/-Remaining/-Reset` (reset is a Unix time); errors are
  `{"error": {"code", "message"[, "details"]}}` (`unauthorized` 401 without `details`, `not_found` 404 with `details: null`);
  a zone's `record_count` counts records, not RRSets (64 vs 58); TXT values are stored quoted, several quoted strings per value.
- Hetzner Cloud DNS writes (probe capture 2026-10-28): create (`POST …/rrsets`), `set_records`, `add_records`,
  `remove_records`, `change_ttl` (`ttl: null` restores the zone default) and `DELETE` all answer 201 with an **Action**
  (`running` at first; poll `GET /v1/actions/{id}` until `success`/`error`); label changes are a synchronous `PUT` (200,
  `hashi.io/owner` accepted as a key). `set_records` with unchanged records still creates an action, so Hashi must diff
  first. Values come back exactly as sent. TXT values must be quoted (`422 invalid_input` otherwise) and no single string
  may exceed 255 characters (422) — Hashi splits. Existing name+type → `409 uniqueness_error` with `details.fields`;
  CNAME beside other types → 422; invalid A/SRV/CAA values → `422 invalid_input` ("invalid value '…'"); an unknown type →
  422 on the field. Missing RRSet → 404 `not_found`.
- Host B has no public IP of its own on the host: the firewall-host model needs an "external NAT" mode (05-firewall.md §1.1).
- The current firewall script re-inserts its NetBird forward rules on every run (≈30 duplicates observed) — Hashi's check-before-insert design must not repeat this.
- The current firewall script's chains, ipset and cron entries are removed by Hashi's first firewall apply (05-firewall.md §3.4); its MTU-route and `/etc/hosts` workarounds are obsolete and not carried over.
- A topology TXT record is consumed by the current firewall script; it must keep existing until Hashi's firewall slice replaces the script.
- Ports 8080–8082 are taken on the Docker host; Hashi's listener ports are configurable and the deployment uses free ones.
- Both Traefik instances use `serversTransport.insecureSkipVerify: true` and log at DEBUG; Hashi's static config will tighten both per service.
- Traefik v3.7.16 (captured 2026-10-28, `testdata/contracts/traefik/README.md`): changed certificate files are reloaded only
  when the dynamic file that lists them changes; `noop@internal` answers 418 (denies as a forward-auth fallback),
  `ping@internal` answers 200 on any path; a loopback entry point used as a forward-auth hop must trust loopback
  forwarded headers or the original host/URI are lost; GitHub's release list mixes v3 and v2 maintenance releases, so
  "latest" means the highest version of the installed major.
- Traefik v3.7.16 traffic options (captured 2026-11-11, `testdata/contracts/traefik/traffic/README.md`): one unknown
  key in any dynamic file makes the file provider load none of its files; a middleware name defined in two files is
  skipped with a warning only; an empty `customRequestHeaders` value removes `X-Forwarded-For`/`X-Real-Ip` for good.
- SSH (captured 2026-10-28 on the dev edge LXC and `alpine:3.23`): Alpine's sshd ships with `AllowTcpForwarding no`, so
  loopback tunnels are refused ("administratively prohibited"); busybox `wget` is always present on Alpine; minimal
  Debian images have neither `curl` nor `wget`.
