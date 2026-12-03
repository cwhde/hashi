# 08 — Hashi Pulse and agent-bound connections

Pulse lets a host report its current addresses without holding any provider credentials.

## 1. Agent

- Go, static binary (`CGO_ENABLED=0`), linux/amd64 + linux/arm64; Docker image on distroless/scratch, < 10 MB compressed.
- Linux install: one-line command (shown in UI): Hashi serves the installer, which downloads the binary from the Gitea release this Hashi version names (checksum verified). The Hashi image does not carry the agent,
  writes root-owned `/etc/hashi-pulse/config.yaml` (0600), installs a long-running systemd, procd (OpenWrt) or OpenRC service, or a cron `@reboot` fallback.
  It downloads with curl, or wget where curl is missing (OpenWrt has only uclient-fetch), and needs no install(1). On OpenWrt
  it also writes `/lib/upgrade/keep.d/hashi-pulse`, so a firmware upgrade keeps the binary, config, service and its boot link.
- Docker install: generated Compose snippet (`network_mode: host` recommended for interface discovery).
- Config: Hashi URL, agent ID, token, interval, optional interface selector.
- Heartbeat: agent version, hostname, private IPv4/IPv6 candidates (per interface), optional user-selected interface,
  timestamp, whether it runs in a container. Retries with jittered backoff.
- Footprint: small enough to run in every Compose stack, dozens of instances per host. Targets: idle RSS ≤ 15 MB
  (S8), average ≤ 6 MB per agent with the short peak of a beat counted in, and no two agents of a host awake together
  by design. No disk writes (except the new file of an update), no local state, no busy loops or polling.
- Between beats the agent replaces itself with a sleeper of about 1 KB (built in, run from memory), which starts it
  again for the next beat; so the config is read again at every beat. A machine that forbids this gets a log line and an
  agent that stays in memory; `HASHI_PULSE_RESIDENT=1` chooses that up front.
- Each agent beats at a fixed point of its interval, taken from its ID, so agents started together (a host boot)
  spread out by themselves. A fresh start waits for that point, at most one interval, before its first beat.
- The agent keeps only the root certificate that verified Hashi, for at most 24 hours, and goes back to the machine's
  full list when that root no longer fits. The public address check always uses the full list.
- The agent also keeps Hashi's address from the last beat that got through. When looking up Hashi's name fails (a DNS
  outage near the agent), it connects to that address; the certificate is still checked against the name. Any other
  failure is reported as it is. Without this, a flaky resolver reads as the agent going down and up (bug 184).
- Updates (ADR 0003): the heartbeat reply names the version this Hashi installs (`ReleaseTag`) and, while the Pulse
  setting "update agents automatically" is on (default on, one switch for all agents), where to fetch it. An agent
  installed on the machine whose version is older downloads its binary, checks the release signature (the public key
  is built in; the signed text names version, architecture and SHA-256), checks that the file runs and reports that
  version, then renames it over its own file; the next beat runs it. Never a downgrade; a failed update is tried again
  an hour later (or after a restart), not at every beat: the release files may not be attached yet when Hashi
  already names the version (bug 186). Docker agents never update themselves: the Compose snippet uses `:latest`. Pulse stays heartbeat-only; firewall or other root-level host functions never go into it
  (ADR 0002, "Host link vs host agent").

## 2. Server model (`pulse_agents`)

Name, ID, token hash, install type, allowed scopes (heartbeat only), heartbeat interval, last seen, last public IP (the
heartbeat's source IP via the client-IP resolver), private IP candidates, selected IP, version, status (fresh / stale /
revoked). Stale threshold setting (default 3× interval).

The selected IP is the agent's main address. The admin can pin it to one of the reported addresses on the agent's
page; the pin wins over the agent's own choice while the agent still reports that address, and the agent chooses again
when it does not.

Reachability check (optional, per agent): Hashi itself tries to open a TCP connection to the agent's selected IP on a
configured port, so the UI can show "Hashi can reach this address" vs "agent reports it but Hashi can't reach it".

## 3. Tokens

256-bit random, shown once, stored as `HMAC-SHA256(pepper, token)`; identifies exactly one agent; can only submit that
agent's heartbeat (cannot read config, list services or trigger syncs); revocable and rotatable. Revoked tokens get `401`.

`POST /api/pulse/{agentId}/heartbeat` — rate limited per agent; validates payload size and IP formats; records reachability
check results (Hashi probes the selected private IP on a configured port, optional).

## 4. Pulse in IP sets

A Pulse agent is used everywhere through a `pulse` IP item (05a-ip-sets.md §2) — scope `public` (heartbeat source
address), `internal` (private candidates, selected one first, optional interface/CIDR selector) or `all`. That one item
type makes an agent usable in every position: firewall allow/block and host access, rule `Applies To`, DNS record values,
service upstreams and connection targets. There is no separate agent-bound target model.

**Public address.** The heartbeat's source address is proof and always wins. An agent that reaches Hashi only over a
private path has none, so per agent the admin can trust its own report (off by default, shown as "self-reported"). Hashi
then asks it to check: it asks Cloudflare over TLS and OpenDNS, both by address because filtering DNS blocks the usual
names, at most every 5 minutes, and reports only if they agree. A token thief could name any single public address for a
trusted agent, which is why this is opt-in; a private or shared-carrier address is refused, and each change is audited.

On an address change (heartbeat with new public address or new private candidates):

1. Recompile every IP set that contains the agent (directly or nested) and notify their consumers (05a §4.2).
2. Firewall consumers: the folded `allow`/`block` and host access are re-planned (05-firewall.md §4.4).
3. DNS consumers: services whose target set contains the agent re-evaluate host matching (03-dns.md §5.2: match →
   `CNAME → on.<host>`, no match → A with the public IPv4); manual records with set values follow the new addresses.
4. Traefik consumers: services whose upstream set contains the agent get a Traefik sync, so Traefik forwards to the new
   address — updating DNS alone would leave Traefik pointing at the old one.
5. Connection consumers: connections whose target set contains the agent mark health pending and reconnect.
6. Status page marks affected endpoints "pending DNS propagation" until the next successful check.

Nothing unrelated is touched; Activity logs the dependency impact (which sets, which consumers).

## 5. Connection targets

Every connection that needs a host/IP (Traefik host SSH, firewall host SSH, AdGuard, future connections) takes an
**address set** plus port, scheme, path prefix, TLS validation mode and expected hostname, or a Pulse agent picked
directly, stored as its hidden one-item set (05a §5.2; SSH targets since bug 198). Addresses are tried in item order. The UI shows, per resolved address, its source (e.g. Pulse agent: last seen, public address, private candidates,
selected address, stale status, reachability from Hashi).

The literal address a host was first added with stays as the last fallback after its address set, so a set gone wrong
cannot lock Hashi out of a host; the pinned host key decides who is who either way. A password has no such key: a connection
with a password may follow a Pulse item only over HTTPS with either the certificate's exact fingerprint or certificate
checks and an expected hostname, refused on save and on every connection otherwise, because the agent's reported address decides where the password goes.

Validation before save: the set is an address set; Pulse agents in it exist and have a heartbeat (or explicit "save
inactive"); port valid; optional connectivity test without leaking secrets; unreachable/inactive saves require
confirmation. A target that resolves to nothing keeps the last working address (invariant 21).

API: `/api/pulse/agents` CRUD, `POST /api/pulse/agents/{id}/rotate-token|revoke`, `GET /api/pulse/agents/{id}/consumers`
(IP sets containing the agent and their consumers), `GET /api/pulse/agents/{id}/install` (one-liner + compose snippet).

## 6. Releases

Pulse binaries (amd64/arm64) with SHA-256 checksums and two signatures over
`hashi-pulse <version> <arch> <sha256>`, Ed25519 (`.sig`) and ML-DSA-65 with context `hashi-pulse` (`.mldsa.sig`),
both required (README invariant 23), attached to Gitea releases on tags; a tag must match the release this Hashi
version installs from, and the release job fails without both signing keys or when its signatures don't verify
against the public keys built into the agent. Multi-arch image, tagged like the main image,
published to `git.juzo.io/juzo/hashi-pulse`; `latest` moves with every version tag.

The agent list shows each agent's version against the expected one: current, older (update pending, or an agent that
cannot update itself) or newer (Hashi was rolled back, or a Docker agent ran ahead).

## 7. Tests that must exist

Token hashing and revocation; heartbeat validation; IP matching → CNAME vs A; `pulse` item resolution for each scope and
selector; a heartbeat change reaches every consumer type (firewall, DNS, Traefik, connection);
stale handling; installer script shellcheck; image size check in CI; update: a newer signed release is installed, a
missing or bad Ed25519 or ML-DSA signature, other version, other architecture, older version or a file that does not run is refused.
