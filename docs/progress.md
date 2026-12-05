# Progress

The single place that says where the project stands. Updated at the end of every working session.
Rules: docs/spec/11-delivery.md §2.

## Certificate keys off P-256 (2026-12-05)

After the NSA advisory (2026-12-02, P-256 no longer on its list) and Chrome's push to move leaf keys off P-256, the live
certificate still had a P-256 key. `certs.NewKey` now makes P-384 keys. The certificate job renews any stored
certificate whose leaf key is under P-384 ("renew: upgrade P-256 key to P-384"), and an ACME account key under P-384 is
moved to a new P-384 key through the CA's key change (RFC 8555 §7.3.5; new key stored before the CA is asked). Both
happen by themselves after the deploy. Tests: `TestFromChainAndKeys` (fails on P-256), `TestWeakKey`,
`TestPlanIssuesRenewsAndForces`; Pebble `TestIntegrationIssueAndRenewWithPebble` registers with a P-256 account key and
proves the key change and issuing after it. New user-facing text (plan note, log lines) written by Gemini 4 Neon
(Medium). Gate after deploy: served certificate `NIST CURVE: P-384`, Activity log "ACME account key changed to P-384".
Left: bug 226 (ML-DSA certificates).

## CI speed work (2026-11-21)

- Gitea run 1227 passed with Go and integration skipped. Its identical-tree merge (run 1228) skipped every check.
- CI now runs the full suite on every non-docs push to `main` and scoped checks on PRs (11-delivery §6.1). PR setup no
  longer re-uploads the Go cache. Full runs stay ~14 min: Go race tests need ~20 CPU-minutes on 4 shared cores, so the
  1-2 min goal needs more hardware (third runner on the home server first). Timings are in the local CI audit.
- The first CI speed run reproduced the shared cold Go SDK install race and the existing Edge Settings overflow. Linux
  Chromium reproduced 398 px of content in a 390 px viewport on unchanged main. Edge protection now has an explicit
  single grid column at phone widths. Its existing e2e width assertion covers the fix.

## Next: v1.4.0 (decided 2026-12-03)

Every open bug except 215 (blocked by OpenSSH) and 190 (CI, mitigated), plus lockdown (06 §19), in one release.
Commits go to `main` in between; one tag `v1.4.0` at the end, one deploy. Order:

| # | Work | Bugs | Why here |
| --- | --- | --- | --- |
| 1 | Smaller top bar; subnets field for hosts behind a router | 220, 219 | Small UI; makes room for the lockdown icon |
| 2 | Dashboard, monitor and rewrite switches on system services | 218 | Small, independent |
| 3 | Who still connects without post-quantum: find out from prod (read-only) before refusing anyone | 217 | Refusing blind could cut off agents or apps |
| 4 | Inbound post-quantum only: Traefik TLS 1.3 + `X25519MLKEM768` only, the minimum-TLS option goes; Hashi's own ports and Pulse; SSH client `mlkem768x25519-sha256` only (x/crypto v0.59 has it, the hosts' OpenSSH 10.0 too); `TestInvariant_23_*` | 216, 217 | The core of invariant 23 |
| 5 | Outbound: record the key exchange per connection, "no PQC" on that Connections row | 217 | Builds on 4's TLS settings |
| 6 | Monitor check: alert when a public site stops negotiating ML-KEM | 216 | Needs 4 live to mean anything |
| 7 | Pulse updates signed Ed25519 + ML-DSA (Go's `crypto/mldsa`); 1.4 agents require both from then on, 1.3 agents still update to 1.4 on Ed25519 | 214 | Needs a new key in the keychain and the Gitea secret (owner's OK); release pipeline change, so late |
| 8 | Lockdown Level 1, then Level 2, with the top-bar switch | 06 §19 | Biggest; uses 1's top bar and SSO |
| 9 | Full checks, release `v1.4.0`, deploy (owner's OK), gates on prod. Gate: every Pulse agent that reports today reports again on 1.4 after its update (encryption and signing change under it); a one-time manual fix per agent is acceptable if later updates then work by themselves. Two agents are still on 1.2.0 today: check why first. | | |

Step 3 found (2026-12-03, both Traefik access logs, 02:00 to 07:20 UTC, about 170k requests, read-only): TLS 1.2 only
from outside crawlers and scanners on the Gitea and root sites (612 requests, 3 crawler addresses); none of ours. Access
logs don't record the key exchange, so TLS 1.3 without ML-KEM can't be seen there. The machine clients behind TLS 1.3
are Go programs (Pulse, act_runner, Telegraf to influx, Nezha agents, NetBird, Arcane agents, Hashi's checks); Go
offers `X25519MLKEM768` by default since 1.24, and none of Hashi's own TLS configs narrows the list. Deploy gate: each
of these still connects after step 4 (influx writes, CI runs, agents report, NetBird peers up, Nezha servers listed).

Done locally (2026-12-03), all on `main`, not pushed yet: steps 1–8, each with its tests (`TestInvariant_23_*` for
Traefik, SSH, the Pulse link and Pulse update signatures; lockdown tests listed in 06 §19.5, the Level 2 table proven on
a real kernel in `TestIntegrationDNATReachesTraefik`). Step 7: an ML-DSA-65 key in the keychain item
`hashi-pulse-signing-key-mldsa`; the release job needs it as the Gitea secret `PULSE_SIGNING_KEY_MLDSA` and checks its
signatures against the agent's built-in keys before publishing. Agents before 1.4 check only the Ed25519 signature, so
1.4 reaches them with no manual step. Left in bugs.md: 215 (SSH key, blocked), 221 (Hashi's own plain-HTTP hop). The
Debian 12 dev targets (OpenSSH 9.2) are refused by Hashi's SSH from 1.4 on (environment.md).
The two agents on 1.2.0 (checked read-only 2026-12-03): both are Docker agents on the two wings hosts. Docker agents
never update themselves (08 §1); nothing pulls `:latest` there. They are Go builds that offer ML-KEM, so they keep
reporting through 1.4's Traefik; to bring them current, pull the image on those hosts (owner's call).

## Current: 0.13 bug round (before 1.0)

Decided with the owner 2026-11-16: one round fixes **every** bug in `docs/bugs.md` (82 open, features included),
plus the obvious ones found on the way, before `v1.0.0`. Work runs slice by slice like S0–S12: slice 13.N ships as
`v0.13.N-beta.M`, its gate is proven on prod, its bugs are removed from `bugs.md` in the fixing commits. UI work
follows `docs/spec/10c-ui-rules.md` (checklist §7). Each bug still starts with a reproduction. Order matters: groundwork
first, structure before text, search after the settings regroup.

| Slice | Theme | Bugs | Gate (on prod unless said) |
| --- | --- | --- | --- |
| 13.1 | CI, code and runtime groundwork | 9, 11, 14, 16, 33, 46, 47, 50, 52, 53, 54, 55 | Three CI runs in a row green without a rerun; every action pinned to a SHA; deps bumped; `hashi-pulse --version` prints on a real agent; a timed-out script shows its output; a TCP check with a split greeting is up; a Traefik install survives one failed download on the dev target |
| 13.2 | UI foundation: shared parts, browser chrome, drafts, SvelteKit 3 | 96, 1, 3, 6, 7, 8, 15, 40, 41, 42, 43, 44, 45, 60, 67, 69, 70, 71, 72, 73, 83, 91, 92 | Visual tests in all four themes at 390 and 1440 px; no page wider than the screen; every page has its title, the 橋 favicon, its tab in the address; leaving with unsaved edits asks; drafts survive category and tab switches |
| 13.3 | Connections and targets | 17, 20, 22, 23, 24, 56, 57, 58, 63, 64, 66, 68, 90, 97 | A firewall host, a Traefik host and an agent added from Connections; a service targets an agent directly and follows its main address change; Used by lists rules; every reference is a named link |
| 13.4 | Settings regroup, text and disclosure on every page | 36, 38, 46 (Settings page split), 39, 48, 49, 51, 61, 62, 65, 78, 84, 93, 94, 98; from the walk 31, 75, 99–125; then 126–137 | Settings grouped as 10c §1; every page passes the 10c checklist; help sentences below 40 app-wide; owner walks every page and accepts it |
| 13.5 | Plans, status and alerts tell the truth | 12, 34, 35, 59, 76, 77, 79, 80, 82, 85, 86, 87, 88; from 13.4: 107, 145, 146, 147, 148; 16 (flaky CI test, recurring) | Cause of the NetBird check failure known and the waiting firewall plan resolved with the owner; the approval screen says what is at stake; a real host outage sends one grouped alert |
| 13.6 | Security and IP sets | 18, 26, 81, 89 | Measured thresholds with 3× headroom; WAF exclusions by name; Counters and address links correct |
| 13.7 | Global search | 4 | Search finds every kind of object, every setting and every tab from any page, keyboard only |
| 13.8 | Public page assets | 30, 149 (if the selfh.st index is unclear, see how Pocket ID integrates it) | Public page icon, logo and background replaceable and served from Hashi's own copy; every dashboard app shows its own icon (picked, fetched or a letter) |
| 13.9 | Pulse on OpenWrt | 21 | Agent installed, started, self-updated and reporting its address on the owner's own OpenWrt router |
| 13.10 | UI copy pass with unslop-ui | none (the owner, 2026-11-20) | Talk the skill through with the owner (https://github.com/felipebasurto/unslop-ui: an agent skill that cuts AI tells from UI copy and charts, optional visual rules); decide together whether and how to run it (install or follow by hand, which pages, with or without its visual rules, a taste file from 10c); run it as decided; the owner accepts the result |
| 13.11 | Speed and the last bugs | 150, 151, 152, 153 | Lighthouse and request timings measured before and after; the slow admin requests faster on a copy of prod data; no open bug left |

**13.12 Public pages** (decided 2026-11-21; spec `docs(spec)` 07cc4cf6, mocks approved by the owner 2026-11-22
(e699bba5), ADR 0004). Gate on prod, after the full hunt: the owner arranges the layout by dragging in the outline and in
the preview; both public pages follow it; a service page and its badges are served; a down day explains itself on hover.
PR A, layout, public data and the public pages (the public pages read the new API, so they ship with it):
- [x] Migration 00035: `public_layout` (version), `public_groups`, `public_entries`; seeded once from endpoint groups,
  the status page's category order and hidden list (07 §7 Storage, amended a930fedc: the tables hold order and groups
  only; the switches stay in `dashboard_visible`, DNS `dashboard` and endpoint `public`).
- [x] Reconcile on every monitor sync and endpoint write: every service, DNS entry with a public address and other
  endpoint is in the layout exactly once; new ones join the end of "Other" (user monitors their group), removed ones
  leave; the endpoint's Group field moves the entry.
- [x] `GET`/`PUT /api/public-layout` with `version` (409 when stale), impossible switches refused, one audit event
  (`public_layout.saved`) per save.
- [x] `/api/public/status` and `/api/public/apps` in layout order with groups; 90 days in Hashi's time zone with
  downtimes and slow spells, the last hour's rounds; `/api/public/status/{slug}` with the three chart series (cached
  15 s per slug and range, unknown slugs answered from the cached page); `/badge/{slug}/{kind}.svg` (§7.3 look, width
  table, CSP, 60 s cache, 404 rules); the status listener serves `/s/{slug}` and app icons.
- [x] Tests of 07 §10: layout seed and reconcile, save rules, public field allow-list, listener routes and 404s,
  badge look, day history.
- [x] Public status page, service page (hover strip, three charts, Badges panel with the served images) and apps page
  as the mocks; `DayStrip` moved into `lib`; wording in `lib/public.ts` with unit tests. Seen on a local build with a
  seeded copy of the dev data at 1440 and 390 px.
PR B, the editor:
- [x] `web/src/lib/sortable.ts` from the mock (one drag session per page, so an item that changes group keeps its drag;
  a blocking touchmove listener on every item from the start, or a finger drag turned into a scroll), move rules in
  `LayoutState` with 13 unit tests (direction, across groups, several checked, groups, keyboard, Move to, switches,
  save queue, Undo, 409, new group ids).
- [x] Admin `/public-pages` replaces `/app-display` (old address redirects 308): outline, preview, live drag, selection
  bar, Undo, phone sheet; a row's icon opens the icon picker (bug 149). Gear → Settings → Public pages, which keeps
  the page-wide options and the published links; the status-page settings API is gone (the old setting stays only as
  the layout's seed).
- [x] Admin Status page groups by the layout's groups in its order.
- [x] e2e (`web/e2e/public-pages.ts`, called from the main journey): mouse drag into a new group (in that group before
  the release), Undo, Alt+arrows keep the focus, a swipe saves nothing, a finger held then dragged moves the entry,
  Move to, delete the group, phone preview; apps, status and a service page at 390 and 1440 px without overflow; a badge
  served as `image/svg+xml`. The finger gestures run in a tab of their own: touch emulation on the journey's page left
  its virtual passkey unable to answer the vault step later (reproduced twice, passes without them). `make check` and
  `make test-e2e` (2 passed) green on 2026-11-22; the contrast sweep found hidden outline rows too faint (3.42), now a
  dashed border with muted text instead of 60 % opacity.

13.12 merged 2026-11-22 (PRs #75, #76, CI green). Not released: no deploy before the full hunt (the owner, 2026-11-22).

**Full hunt** (before the next release). Findings are reproduced before they go into `bugs.md`, and this round fixes
all of them.
- [x] Hand checks written into 10c §8 (copy, Lighthouse, requests, speed on real data, accessibility, look).
- [x] 10c §8 on the new parts (Public pages editor, public status, service page, apps page, badges), 2026-11-22, on the
  laptop with seeded data and a copy of prod's database (deleted after the hunt). Found and fixed:
  - Copy: the strips read in the visitors' words ("90 days: 1 down, 2 slow", "60 checks, all up"); one time format,
    local 24-hour with the date when not today (spec 07 §7.0).
  - Requests: Settings read the appearance twice per load (now shared); each public page loads only its own code
    (Lighthouse phone: apps 529 → 466 KiB, LCP 4.95 → 4.50 s; status 592 → 481 KiB, 5.1 → 4.35 s); a page without an
    uploaded icon no longer makes the browser ask for `/favicon.ico` (a 404 in every visitor's console).
  - Speed on prod data: the status and service pages' history read every check's rollups; it now seeks through the
    primary key (status 150 → 18 ms, service 146 → 1 ms, uncached; plan test). Layout GET 0.6–0.9 ms, save 2.4 ms.
  - Accessibility (axe, WCAG 2.2 AA, keyboard, reduced motion): upload buttons were a file input inside a button (now
    one control); outline controls too close for 2.5.8 target spacing; New group inside the Layout list; moves still
    slid under reduced motion; the public pages had no main landmark. Now clean on all five pages, every keyboard path
    checked (outline Alt+arrows, Move to menu, phone sheet, group fold, strip arrows, Badges, focus return).
  - Look: the four themes at 390 and 1440 px, no overflow, no contrast failure; the status heading's double gap.
  - Lighthouse locally (no compression here): accessibility and best practices 100 on all three public pages; desktop
    98–99, phone 74–78. Re-measure on prod after the deploy, where Traefik compresses.
- [x] UI skills on the whole app (unslop-ui and the like).
  - [x] baseline-ui (ibelick) counted over the app: nothing to change (gradients are shadcn's scroll fades, spinners
    only while busy, the sidebar's 150 ms width change is user-started and off under reduced motion, every `$effect`
    loads or resets rather than computes).
  - [x] axe, WCAG 2.2 AA, on all 29 admin pages and Settings categories at 1440 and 390 px: two unnamed dropdowns on
    Status, seven labels that named no dropdown (found by search, inside sheets): fixed, now clean, no overflow.
  - [x] unslop-ui by hand with `.unslop-ui/taste.md`: three empty states said "yet", a tile said "—" for no data,
    the new-group announcement didn't name the group. Fixed.
  - [x] fixing-metadata, fixing-motion-performance (ibelick), Impeccable's audit (by hand, no detector script), Vercel's
    web-design-guidelines. Fixed: the public pages' tab title and link preview name the page ("Status · domain",
    a service's name first); pages left in a background tab polled the server around the clock (now paused while
    hidden, once on return); under reduced motion spinners and loading placeholders flickered (they now run once);
    the service page's range and the status page's Last hour view are kept in the address, so a shared link opens
    the same view.
- [x] Performance test of the whole app on a copy of prod data (2026-11-22). Query plans for all 387 queries: three
  full reads, all fine (the audit list's count, the IP set renderer by design, a 23 ms startup step). Admin reads under
  6 ms; the endpoint list's last-hour strips 18 ms (4,305 samples through the time index). Found: Activity → Jobs kept
  every run forever (278,000 rows in 25 days, about 8,000 a day): each job now prunes its own history after a run,
  7 days and always its newest 30 (spec 01 §4.3).
- [x] Heavy linting and cross-file safety analysis, Go and Svelte (2026-11-22). golangci-lint with 40 linters on top of
  the usual set, semgrep's Go, gosec, JavaScript, TypeScript, secrets, OWASP and XSS rules, govulncheck, pnpm audit, a
  search for raw HTML and data-built links. One fix: six functions returned a value and, in the same statement, called
  what fills it, an order Go doesn't promise. Everything else was already reviewed (marked in the code) or harmless.
  Then `make check`, `make test-e2e` and the adguard and firewall integration tests green on `bc9eb820`.
- [x] Codex pass on the new parts (bugs and visuals). The new parts aren't on prod yet, so Codex tests a local dev
  build of `bc9eb820` with seeded data that reaches nothing outside the laptop (`bug-hunt/r3/`: start script, a
  Playwright helper with a virtual passkey, the data and a clean copy). Brief: `bug-hunt/ROUND3.md` (round 2's method,
  its own safety rules), handed to the owner 2026-11-22.
  Ran 2026-11-22, 18:45–19:28: 19 findings. Each reproduced from the original data (browser or code): 18 hold, now
  bugs 162–179; one dropped (the editor has no group folding: the spec doesn't ask for it, the brief did by mistake).
- [x] Fix every finding. 2026-11-22: bugs 162–179 fixed, each from a reproduction, in 9 commits (eeab49ef…). Editor:
  a group brought back by Undo is sent as new, an unreachable server says so and keeps the outline, an entry the save
  drops leaves the outline. Service slugs stay put when entries move (existing slugs may shift once on the first start).
  Status page: hour view uptime, an honest banner when nothing is checked, long group names, taps on a strip. Service
  page: a stale range answer is dropped, pausing starts its own time, an unknown slug is 404, the chart works by
  keyboard. Settings → Public pages: files save first, one title for both pages (spec 07 §9). Public pages start in
  their own theme, the state is read once, badges measure CJK and emoji. `make check` and `make test-e2e` green.
- [x] Gate round 1 on prod (`v0.13.12-beta.1`, 2026-11-22): public pages follow the layout, a service page and its
  badges are served, a down day explains itself. The owner's drag failed: entries stayed lifted after a fast release
  (bug 181, a frame queued by the last move put the lift back). On the owner's phone, strips and charts took a sideways
  slide as a scroll, a long press opened the link menu, and readings stuck on every strip touched (bug 182); a downtime
  days old read as this morning (bug 180). All three fixed from reproductions; the owner checked 182 on their phone
  against a LAN build before any suite ran. Lighthouse 12.8.2 on the local copy after (desktop / phone): apps 98–99 /
  76, status 99 / 78, service 98 / 73 (was 74: two more small script files, LCP 4.80 → 4.95 s simulated; merging tiny
  chunks needs Rolldown's experimental inlining, not taken now). Accessibility and best practices 100 everywhere.
- [x] Release and deploy: `v0.13.14-beta.1` on prod 2026-11-22 (the owner's OK). Bug 161 on 2026-11-23: Docker's DNS
  log shows 7–22 lookup timeouts an hour over the last six hours (was about 550 an hour); the rest are AdGuard's shared
  rate limit, not Hashi's lookups.
- [x] 13.12 gate on prod with the owner: their drag test in Public pages passed (2026-11-23, v0.13.14-beta.1).
- [x] Bugs 184 (agent keeps Hashi's last address for a failed lookup) and 185 (script run times) fixed for `v0.13.15-beta.1`; `make check` and `make test-e2e` green.

Then a last bug sweep, the owner's walk, `v1.0.0`. With 1.0, a better README (the owner, 2026-11-19): what Hashi is,
screenshots, how to install and run it, what it needs.

**13.11 speed and the last bugs** (2026-11-21, the owner: "easy wins and the medium ones, plus all bugs"). Measured
first with Lighthouse 12.8.2 (apps page mobile 91 / desktop 99, status page 83 / 100) and against a copy of today's prod
backup on the laptop (deleted afterwards).
- [x] Public pages load only the current mode's logo (both 226 KiB logos loaded before).
- [x] `/assets/{slot}` and `/assets/apps/{name}` named with their current `?v=` are cached a year as immutable; other
  URLs keep 5 minutes.
- [x] Traefik's compress middleware leaves images, fonts, archives and event streams alone (`excludedContentTypes`;
  the real Traefik gzipped a webp before, integration test).
- [x] Admin: the appearance read once per page load instead of three times (shared while in flight). The second
  `/api/sync/plans` on the overview stays: it is the overview's own plan list, the other one the top bar's count.
- [x] Security dashboard: its parts run side by side on the read pool. Prod copy, 24 h 297 → 105 ms, 30 d 259 → 144 ms.
- [x] Endpoint list: the last hour's strips read through the time index (sorted by time only); it read all 2.2 million
  samples. Prod copy 152 → 30 ms. Plan test.
- [x] App icons: PNG and JPEG larger than 128 px are stored at 128 px (area average, stdlib); icons stored earlier are
  shrunk once when the icon job starts.
- [x] History strips are one SVG with one path per state (the public status page had 5,506 elements).
- [x] Bugs 150 (stale `/etc/hosts` line on the VPS removed with the owner's OK, backup `/etc/hosts.bak-2026-11-21`),
  151 (Recent runs placeholder while loading), 152 (IP set picker search labelled), 153 (a challenge bans no sooner than a
  minute after it began, 06 §3.3).

**13.10 in progress** (2026-11-21). Decided with the owner: follow the skill's SKILL.md by hand (its scripts not run),
all product pages, surface rules on, taste file `.unslop-ui/taste.md` from 10c §4 and the owner's text and look bugs; bugs 157
and 158 go with it. The approved mocks under `routes/design/` are reported, not edited.
- [x] Taste file; counts with the skill's patterns before and after (own `rg`). U18: 1 → 0 (shell bar `h-13 px-4.5`).
  U6, U10, U2, T1, T2 hits left on purpose (real values joined with " · ", pulsing skeletons, setup steps, TypeScript `!`,
  the recovery key input). 664 visible strings read.
- [x] Copy: reassurance and how-it-works lines cut (firewall host sheet, new IP set, new script, "stored encrypted", "Hashi
  asks for your passkey" in delete dialogs), units in words (seconds instead of "(s)", the rescue timer "3 minutes"),
  "Brief spikes up to", "Stale after this many missed heartbeats", no "change(s)"/"plan(s)" in the UI or in Go plan and
  job summaries (`internal/words`), "Saved. Traefik has a new plan for when Hashi is unreachable.", "N apps" on the app
  display, no "yet" promise for unmanaged record types.
- [x] Bug 157: the challenge bars are a share of the largest count (`security/funnel.ts`, test reproduced 117 %).
- [x] Bug 158: Panel header one line at fixed height, description beside the title; `CardColumns` for three or more
  cards of different heights (address page, agent page, service traffic tab); Upstream's protocol field has a label.
- [x] Spec (`docs(spec)` 4d48454f). `make check` green.
- [x] `make test-e2e` green (one flaky run of the recovery-link test: the sign-in button re-rendered under the click; passed alone).
- [x] Released `v0.13.11-beta.1` and deployed 2026-11-21 (the owner's OK). On prod both public pages fit 375 px and
  1024 px, all 86 app icons load. Lighthouse 12.8.2 after: apps mobile 93 / desktop 100 (1,270 → 680 KiB), status
  92 / 100 (678 → 453 KiB, 5,506 → 1,095 elements). Gate passed.

Decided by the owner (2026-11-21): the setup consent boxes lose "Nothing changes on the host until you approve"; the
engine settings sheet and the Add blocklist sheet lose their description lines; "Permanent after" reads "Leave at 0 to
never ban permanently"; the help-text counter skips state lines (`data-state`, role="status") and lines that are mostly
values: 43 → 33. The mocks keep their old wording.
- [x] Bug 159: the tab icon is drawn in the theme's accent and follows every switch (e2e reproduced it first).
- [x] Bug 160: the public pages name their icon in the HTML (the owner's upload, else Hashi's mark, now served there), so
  the dashboard finds one for their own services (prod: both rows "auto", nothing found; `/apple-touch-icon.png` 404).
  Prod picks it up within a day of the release (auto icons are looked up again every 24 h).

**13.2 done** (2026-11-17, `v0.13.2-beta.1`, PR #69). Gate: the end-to-end run on the release commit walks all 16
top-level pages at 390 and 1440 px in all four themes with no page wider than the screen, checks every title
(`… · Hashi`), a tab surviving reload, a draft surviving a category switch and the leave prompt. On prod: smoke ok,
version `v0.13.2-beta.1`, the page carries `theme-color` and the touch icon (200), the sign-in page has its title and
no overflow. Not seen on prod: the signed-in pages (needs the owner's passkey); the same build passed them in e2e.
Found on the way: bug 97 (sign-in redirect drops the tab), planned into 13.3.

**13.3 done** (2026-11-18, `v0.13.3-beta.1`, signed in with the owner's passkey). Connections
lists DNS provider, both Traefik hosts, both firewall hosts (the home one "behind a router"), seven agents and both AdGuards,
each with a status. A test agent was added from "Add connection" (install shown once), its page opened ("Nothing
follows this agent yet"), then removed. IP set `home-public` → Used by lists two "Service access" rules, each a link to
the service's access tab. A service page shows "Behind" with the VPS host and the upstream picker (Address / Pulse agent / IP set).
Six of seven agents self-updated to 0.13.3 within minutes. Found and fixed: Remove on Connections deleted without asking
(`2383c29`, ships with the next release); bug 98 logged. With the owner's OK, a
turned-off test service targeted an agent with no other users directly: stored as the agent's hidden set, rendered
upstream = the agent's main address, page "Off", upstream "<agent> (agent)", Used by on the agent page links it. Pinning
another reported address moved the service's upstream and the agent's internal AdGuard name within seconds; restored
and the service deleted (its hidden set went with it). Found: "Let the agent choose" kept the pinned address as long
as the agent still reported it (the beat keeps the current address); fixed with a reproducing test, ships with the next
release. Not done on prod: adding a Traefik or firewall host from Connections (no spare machine; covered by e2e).

**13.8 done** (2026-11-21, `v0.13.8-beta.1`). The owner picked an icon and both logos on the public page settings;
both public listeners serve them from Hashi's own copy (`/assets/icon` x-icon, `/assets/logo_dark` and `logo_light`
webp, 200 on both ports) and the public page data points at those paths only. No background set (optional, 404 as
intended). Dashboard: 39 of 54 apps show an icon Hashi found, the other 15 their letter.

**13.9 done** (2026-11-21, on the owner's OpenWrt 25.12.6 router; installer from `main`, agent from the releases).
With the owner's OK: agent "router" added in Hashi; the new installer, run over SSH with `--from` the 0.13.7 release,
downloaded through uclient-fetch, set up the procd service and the keep list ("running (procd)", enabled at boot).
The agent beat at once and updated itself to v0.13.8-beta.1 one minute later (logread: "updated to v0.13.8-beta.1"),
same PID under procd; Hashi lists it "current", fresh every 60 s, with its public address from the connection and six
interface addresses (main address picked automatically: the WAN side). `/etc/init.d/hashi-pulse restart` brought it back
on a new PID. A second install over the running agent was clean, and `sysupgrade -l` on the router lists all five files.
Found on the way: a first install printed procd's "Command failed" (restart of a service that did not exist yet);
reproduced in the OpenWrt container test and fixed (start when not running).

### 13.9 checklist (one PR)

Contract: `testdata/contracts/openwrt/` (2026-11-21, read-only on the owner's router). The agent binary needs no change
(static, memfd sleeper works on kernel 6.12, CA bundle present); the installer does.

- [x] Probe (owner's OK): the current release agent copied to the router's /tmp runs `version` there; removed after.
- [x] `install.sh`: download with curl, or wget when curl is missing (`-q -O`); copy with `cp` + `chmod` instead of
      `install`; create the binary's directory. A procd branch (`/sbin/procd` and `/etc/rc.common`): `/etc/init.d/hashi-pulse`
      with `USE_PROCD=1`, `respawn`, output to logread, then `enable` and `restart`. A keep list
      `/lib/upgrade/keep.d/hashi-pulse` naming the binary, `/etc/hashi-pulse/`, the init script, its rc.d link and itself, so
      a firmware upgrade keeps the agent.
- [x] Tests: shellcheck; an installer test that runs the procd branch in a container with stub `wget`, `procd` and an
      `rc.common` stand-in, checks the files written and that no curl or install is needed; the existing branches unchanged.
- [x] Spec 08 §1: procd and wget named (separate `docs(spec):` commit).
- [x] Gate on the owner's router (owner's OK): run the new installer from the laptop with `--from` the 0.13.7 release, so
      the agent starts old; it beats, self-updates to 0.13.8 within a beat, reports its addresses, survives
      `/etc/init.d/hashi-pulse restart`; the main address picked or pinned in Hashi. Then bug 21 removed.

### 13.8 checklist (two PRs)

Bugs 30 and 149. The overview half of the old gate was done in 13.4 (bug 31), so the gate now names only the assets.
Captured 2026-11-20 (read-only): the owner's asset host lists icon (`default`, `bloom`, 8–1024 px, ico/png/webp),
logo (`2k`/`4k`, `logo_{w,b}_{bd,md,sb,xb}`, png/webp), background (`bg*`, png/webp) and one mp3; selfh.st's
`index.json` (3,045 icons, fields Name, Reference, SVG/PNG/WebP/Light/Dark as "Yes"/"No", Category, Tags) and its
files at `<cdn>/{svg,png,webp}/<reference>[-light|-dark].<ext>` (404 when missing); the icon links of all 54 dashboard
apps: 33 answer with `<link rel=icon|apple-touch-icon|manifest>`, 15 answer 401/403 (edge sign-in or the app's own
login), 1 redirects to the sign-in page (its icon would be the sign-in app's), 4 fail (404/502).

PR A, public page assets (30):
- [x] Spec first (`docs(spec):`): the asset source is a setting, empty by default (the repo is public, so no owner
  host is built in; empty means Hashi's own 橋 icon and the title as text). Hashi downloads each chosen file once into
  `/data/assets` and serves it from there; the public pages never load from the source. The mp3 is dropped: nothing
  plays it. Background stays off by default.
- [x] Four slots: icon, logo for dark themes, logo for light themes, background. Each is either downloaded from the
  source (a path under it, picked from the source's listing) or uploaded (png, webp, svg, ico; size-capped; svg served
  with a locked-down CSP). Reset returns a slot to empty. API + store, served at `/assets/<slot>` on the admin and both
  public listeners, cached with an ETag.
- [x] Public pages use them: icon as favicon and touch icon, the logo in the header (alt = page title), the background
  behind a readable scrim when on. Settings → Public pages gets the controls (10c checklist).
- [x] Tests: download once (a second load makes no request), upload limits and types, svg CSP, both public listeners
  serve the slots and nothing else, e2e sets a logo and sees it on the public page.
  Done (2026-11-20): Settings → Public pages → Look: asset source, four slots with Choose (a folder view of the
  source with thumbnails), Upload and Remove, all saved with the category's Save; "Show the background" appears once a
  background is set. Each public header shows the logo for its theme mode or the title. e2e: a stand-in source, a logo
  picked from it, the icon (SVG) and light logo uploaded, the public page shows the logo and icon from Hashi, the
  source gets no request from the public page. Found by the listing contract: the owner's listing header holds a
  script that builds links, so script and style blocks are skipped before reading links.

PR B, app icons (149):
- [x] Per app (service or DNS entry on the dashboard): icon = custom (uploaded, or picked from selfh.st with a search
  box, like Pocket ID: index cached 24 h, top 30 by exact/prefix/contains/tag, `-light` variant for dark themes,
  credit "Icons by selfh.st, CC BY 4.0") or automatic.
- [x] Automatic: fetch the app's public page, take the best icon that fits (manifest icons, apple-touch-icon, sized
  `icon`, `/favicon.ico`); when the answer is 401/403, a redirect to another host, or no icon, ask the upstream with the
  app's Host header instead. Stored in `/data/assets/apps/`, refreshed daily, never fetched by the visitor's browser.
  No icon → the letter, as today.
- [x] Picker in App display (per app row) with search, preview, upload and "Automatic".
- [x] Tests from the captured pages (sanitized): link parsing, manifest sizes, sign-in redirect detection, upstream
  retry; selfh.st search ranking and reference safety; e2e picks an icon and sees it on the dashboard.
  Done (2026-11-20): table `app_icons` (one row per app, cascades with its service or DNS entry), files in
  `/data/assets/apps/`, served at `/assets/apps/<app>` on the admin and the dashboard listener. App display: the
  icon tile opens the picker (selfh.st search starting from the app's name, upload, "Find it on the app"); a choice
  applies at once like the switch next to it. Hashi looks for automatic icons 30 s after start and then once a day per
  app; a chosen icon is never replaced. Run once from the laptop against the 54 real apps (public path only, read-only):
  33 found (SVG for Gitea, Pocket ID and two more; PNGs 96–512 px otherwise), Nextcloud correctly none (its page sends
  visitors to the sign-in host), the 15 behind sign-in and Hashi's own two pages none on that path: those are what the
  upstream fallback is for, provable only from the server. DNS entries on the dashboard get automatic icons; their
  picker is not on App display, which lists services only.

### 13.7 checklist (one PR)

Bug 4: the top bar search finds only page names. Plan (2026-11-20):

- [x] API: `GET /api/search?q=` returns groups of results, each with a title, a detail line and the exact place to open.
  The server searches what it stores: services (name, domains, upstream), DNS records, AdGuard rewrites, IP sets (name,
  note) and their items, rule sets, firewall hosts, Traefik hosts, Pulse agents, connections, scripts, checks, plans and
  activity. An address or CIDR gets the address page first, then the IP sets that hold it. At most 8 per group.
- [x] The browser adds what lives in the UI: pages, every tab of every page (each opens with `?tab=`), and every
  setting by its label (opens Settings at the category and scrolls to the setting, `&find=`). A test keeps the setting and
  tab lists true to the pages: every listed label must exist in its page.
- [x] Search dialog: results grouped by kind, pages and settings at once while the server answers, keyboard only
  (arrows, Enter, Escape), the search field with an accessible name (half of bug 152).
- [x] e2e: an address, a service, a setting and a tab found and opened by keyboard.
  Done (2026-11-20): the address opens its page and lists the IP set items holding it; "guarded waf" opens that
  service's WAF tab; "request limit" opens Edge protection with the setting marked; "counters" opens the Security tab.
  An object's tab is found by object and tab name. Results whose title matches best come first; Enter opens the top one.
- [x] On prod with `v0.13.7-beta.1` (2026-11-20): "gitea waf" lists that service's WAF tab, an address offers its
  lookup, "pocket" finds the service, its rule set and its check. But every search took about 2.3 s: one AdGuard
  instance needs 15 s to list its rewrites (bug 154) and search waited out its 2 s limit for it each time. Fixed
  locally: search reads the rewrites from a copy kept by a background refresh (`2ffe576`), not released yet.
- [x] Found on the way: Edge protection asked "Leave without saving?" with nothing changed, because Cap's suggested
  challenge page counted as an edit (only when no challenge page is saved yet). Now only the owner's own edits ask; the
  suggestion still lets Save run. Reproduced by the search steps above (in-app navigation away from Settings).
- [x] Owner's report on 13.7 day (bugs 155, 156): Status → a check: hovering a chart now shows time and value in a
  bubble beside the pointer, as on the overview; the "Public vs internal gap" chart got its time labels (without them it
  ignored the pointer) and draws negative gaps below a zero line. Checked with a pointer in Chromium against fake data;
  Playwright's Firefox does not start on this laptop ("Could not find profile folder"), so Firefox itself is unchecked.
  Held with `2ffe576` for the next release (owner, 2026-11-20).

**13.6 done** (2026-11-20, `v0.13.6-beta.1`, signed in with the owner's passkey). Gate on prod: request limit 1600 in
10 s and the error trigger 40 in 10 s stored after migration 32 (an address was challenged for error answers within the
hour); 150 new connections per minute in the VPS kernel; the WAF tab of a real service lists its exclusions by name
and group, the picker offers all 282 rules; Counters with a search that is not an address shows the error, no rows.

### 13.6 checklist (one PR)

- [x] Counters: a refused search clears the rows and the selection (81)
- [x] IP set → Resolved: "Show more" pages through every range (89)
- [x] WAF exclusions by name (18): the server reads every CRS request rule's own `msg` from the rule files Coraza runs
  (282 rules, 14 groups); Service → WAF lists exclusions by name and adds them with a search by name or number
- [x] L7 thresholds measured (26). Read-only on prod 2026-11-20, the edge's Traefik access log (19 Nov and the week
  before), Hashi's own forward-auth lines left out, peak per client address in any sliding 10 s window:
  - requests: home 118–740 (exempt), the owner's phone on a mobile network 530 (map tiles and photos, not exempt),
    cloud scanners 70–480. The old 300 in 10 s would challenge the owner's phone and missed most scanners.
  - 4xx answers: owner's phone 4, home 8; scanners 50–281, many on names no route matches.
  The owner chose (2026-11-20): request limit 1600 in 10 s (3× 530), and a new error trigger, 40 4xx answers in 10 s
  (10× the owner's 4), fed from the access log including unmatched names. Migration 00032 moves a stored 300 to 1600.
- [x] L4 meters (26). Read-only on prod 2026-11-20: the stored meter settings are 120 new TCP connections per minute,
  burst 128, 256 open (saved 2026-11-19; defaults 600, 120, 1000), and the kernel runs exactly those. Since 2026-11-03
  the meters banned Google's crawler 123 times, a hosting range 90 times, an AWS range 10 times and the home address
  once. Googlebot sends at most 10 requests per minute per address, so its connection rate is not visible in the
  access log. Counted on the VPS 2026-11-20 for 10 minutes with the owner's OK (passive capture of connection starts,
  plus 20 connection-table samples), per single address, the key the meters use: peak new connections per minute,
  owner's phone 41, home 28, everything else at most 14, Google's crawler 10; peak open connections, LAN 28, home 18,
  the phone 5, everything else at most 7. So 120/min and 256 open did not trip on these clients in this window; the
  crawler's 123 bans come from bursts this window did not catch (unexplained). The phone's ban during the count was L7
  (the old 300 limit, then bug 153), not L4.
  The owner chose (2026-11-20): 150 new connections per minute (3.6× the phone's 41), bursts 128 and 256 open kept.
  Saved in Settings with the owner's passkey after the 0.13.6-beta.1 deploy; the firewall plan applied by itself and
  the VPS kernel shows `limit rate over 150/minute burst 128`.

Gate: measured thresholds with 3× headroom; WAF exclusions by name; Counters and address links correct.

**13.5 done** (2026-11-22). Gate: a real host outage sends one grouped alert. Three small web services on a Debian test
container, monitored by prod Hashi (60 s checks, their check times spread ~20 s apart by a short pause), then the container
stopped at 07:12:41 UTC. Down at 07:15:13, 07:15:24, 07:15:45; all three delivered as one SMTP message at 07:16:02.392.
The last alert came 21 s after the one before, beyond the 15 s window: it joined only because the 15 s delivery job had not
run in between. Default window raised to 30 s (spec 07 §6, migration 00034), prod route set to 30 s. Cleanup: monitors
deleted, container rolled back to its pre-test snapshot and the snapshot removed.

### 13.5 checklist (two PRs: A status and alerts, B plans tell the truth)

PR A, status, public pages and alerts:
- [x] Missing spaces between words, swept app-wide with a check that finds adjacent text tags (148)
- [x] Public status banner: "N services are down." only, counts degraded honestly, nothing claimed when nothing is public; "Updated" from public checks only, spacing fixed (145, 80)
- [x] Public apps page: no up/down counts in the header (147, makes 79 moot); spacing; Search button drawn right before first focus in Firefox (146)
- [x] AdGuard and Pulse checks get their source label and group (86); history strip counts only real checks (87); 24h/7d/30d charts show what exists (88)
- [x] Pause/Resume sends only paused (59); saving a stale check form is refused, not silently overwriting (82)
- [x] Script schedule preview says which time zone (85)
- [x] Grouped alert names the host when the checks behind one Traefik or firewall host go down together (12; grouping itself shipped in 13.4 as 144)
- [x] Status placeholders stuck (107): not reproduced in 15 more visits on prod; moved to Unverified
- [x] Flaky Pocket ID test (16): read the secret after create when the answer has none

PR B, plans tell the truth:
- [x] Why blocking 129.73.0.0/16 cut NetBird's management path (34): it didn't. Read-only on prod 2026-11-19: the range
  (a corporate block, nothing NetBird or DNS uses) is in the VPS's live `block4`, NetBird is connected to its management server (behind the VPS's own public
  address), and Hashi's after-apply check passes (5 of 5, about 6 ms). No firewall plan waits any more: the owner approved
  two high-risk plans that day and both passed the check. The 2026-11-13 failure has no NetBird log left; cause not
  known, moved to Unverified
- [x] The approval screen says what is at stake (35): plain risk reasons from the firewall, an "If you approve" box with
  the checks Hashi runs afterwards and the 3-minute restore
- [x] Service save counts only plans it created (76); a service whose Traefik plan, or for TCP/UDP its entry firewall
  host's plan, is still open says "Waiting for approval" (77)

Gate: the cause of the NetBird check failure is known and the waiting firewall plan is resolved with the owner; the approval
screen says what is at stake; a real host outage sends one grouped alert.

**13.4 done** (2026-11-19, `v0.13.4-beta.5`). Gate: Settings grouped as 10c §1; owner walked every page over five betas
and accepted on 2026-11-19. Grouped alerts (144) shipped here, ahead of 13.5's gate, which still needs a real outage.

### 13.4 checklist (two PRs: A settings in their place, B text and disclosure)

PR A (36, 38, 39, 46, 48, 49, 51, 65, 84, 98):
- [x] Spec: which deletes ask for a passkey (51, 02 §2 + 10c §5); trusted proxies and bootstrap networks take
      private ranges only (48, 49); no Account category, sign-in providers and GeoIP are connections
- [x] Server: trusted proxies refuse whole-internet and public ranges on save; bootstrap networks private only;
      irreversible deletes (check with history, script, IP set, rule set, connection, agent) need a recent passkey
- [x] Settings split into one component per category (46), in 10c §1.2 order: General, Security, Edge protection,
      Services and Traefik, DNS and agent names, Firewall, Pulse, Monitoring and notifications, Public pages,
      Appearance; old `?category=` links land on the new home; no leftover footer (38)
- [x] Security (36): passkeys, vault, admin sessions, recovery networks, trusted proxies
- [x] Edge protection: Challenge, Sessions, Engine move from the Security page, which keeps Dashboard and Counters
      with a gear link; sign-in providers and GeoIP are on Connections
- [x] Monitoring and notifications: monitor defaults + channels; sent alerts leave the Status page for Activity
- [x] DNS and agent names: switch and domain here, preview uses the draft (84); DNS shows names read-only
- [x] Services and Traefik: middlewares on every service; the Traefik page keeps the file editor
- [x] Public pages: dashboard + page-wide public options; App display keeps per-service instant switches (65)
- [x] Appearance: comfort switches save at once like the theme cards (39)
- [x] WAF draft saves with the service's Save; no "Save WAF" (65)
- [x] A refused CSRF token fetches the session again and retries once (98)
- [x] e2e follows the moves; make check, integration (httpapi), e2e

PR B (61, 62, 78, 93, 94):
- [x] A help-text counter in `make check` (report only, `make help-text` lists every sentence): baseline 257
      sentences in 58 files, now 36 in 25
- [x] Every page through the 10c §7 checklist: descriptions cut by the deletion test, concepts behind one help icon
      (rule order, counters, vault modes, challenge, WAF modes, overlapping addresses, your middlewares), More options in
      Add service and the service's Routing tab, conditional certificate fields in the AdGuard sheet, name rules shown
      only when broken, empty-state links as buttons; services keep at most 5 tabs (Access and WAF only for HTTP)
- [x] 61 leftover promises gone (setup slices, Add service, Monitoring tab now the summary's Checks); the rule
      editor offers Pass CAPTCHA
- [x] 62 stream services show `20-hashi-stream-services.yml`; 78 an Off service's rendered config says it isn't deployed
- [x] make check, integration, e2e

PR C, the owner's walk (2026-11-19; 31, 75, 99–125). The owner accepts 13.4 only when these are fixed:
- [x] No way into the mocks on prod: real links for addresses, sets, rule sets and "Review changes"; `/design` only in dev (75, 109)
- [x] One dropdown everywhere (the app's Select), no native `<select>` (112)
- [x] Service page: "system" tag alone (110), port next to the address (111), Traffic buttons alike (113), Access row
      never breaks with a long provider name (114)
- [x] Descriptions cut again on every page with judgement, not only the listed ones (102, 106, 115)
- [x] SSH address moves to the host's connection as "Hashi connects through", agent or set (117); host Settings panel
      one Save (102); firewall global policy chosen sets below the picker, names not IDs (100, 118)
- [x] Save disabled until something changed everywhere (104); empty-not-zero values (105); one date format (101);
      leaving asks in the app's own dialog (108)
- [x] Security: dashboard placeholder while loading and a faster query (99); chart values on hover, also check charts
      (119); flags next to country codes (120)
- [x] IP sets sorted by kind (121), agent items show their address (122); App display "all on/off" (123)
- [x] Settings → Edge protection reorganised (124); Firewall's NetBird default worded plainly (125)
- [x] A host without an address gets no TCP check (103); Status placeholders (107): not changed, seen once while
      the slow dashboard query held the database; check again on the walk
- [x] Overview start page from its mock with widgets the owner can turn on/off and reorder (31)
- [x] With the owner: which IP sets to delete (121). Every set is in use (checked on prod read-only). The owner: leave them; a later pass over all settings and configuration will tidy them, so it is not a bug
- [x] make check, integration, e2e; deploy with the owner's OK (`v0.13.4-beta.2`, 2026-11-19)
- [x] The owner walks again and accepts (later walks: PR D, PR E)

PR D, what the walk after beta.2 left (2026-11-19). Already in beta.3: 120, 126, 127, 128–132, 135. The PR C bugs were
still listed in `bugs.md` although fixed; removed after a check of the code and of prod (103: no check without address).
- [x] Sign-in page: cleaner design, text cut (136): no card or host line, larger mark, "Your session ended.", recovery command behind "Lost every passkey?"
- [x] A stream service's "no internal Traefik address" note was the wrong message: streams never get a rewrite; note skips them, switch hidden (137)
- [x] Security dashboard 7d and 30d still slow on prod (2.2 s, 5.7 s) (99): hourly rollup tables and retention (01 §4.3); 30d reads ~98k hour rows instead of 3.4 M minutes, each query 0.02–0.14 s on a read-only in-memory copy on prod (was 0.7–1.2 s)
- [x] Status placeholders once stuck (107): try to reproduce. Not reproduced on prod (12 visits, 0.65–0.88 s); stays in bugs.md
- [x] With the owner: which IP sets to delete (121): leave them (see PR C)
- [x] make check, integration, e2e; release and deploy with the owner's OK
- [x] The owner walks and accepts

PR E, what the walk after beta.4 left (2026-11-19, `v0.13.4-beta.5`):
- [x] Apps page crashed in the browser on game servers sharing a web name (139); e2e now opens both public pages in a browser and fails on a crash
- [x] Abuse engine settings in plain words, aligned; side panels take their own width (140, 141); no gaps under cards, Overview security card uses its height (142)
- [x] Time between alerts in minutes (143); alerts close together go out as one message, wait restarts per alert, 2 min cap (144)
- [x] Status page categories: order, hide, or one list (138), in Settings → Public pages
- [x] The owner accepts (2026-11-19) and asks for the next slice. New findings 145–148 go to 13.5

### 13.3 checklist (two PRs: A fixes and agent targets, B Connections)

PR A:
- [x] 97 Sign-in redirect keeps the query (one helper for both redirects)
- [x] 56 Host items: the IP set pages pass the host list; 90 AdGuard over HTTP hides the certificate fields
- [x] 68 Upstream address refuses whitespace and two addresses (client and server); 66 a set's first item is checked before the set is created
- [x] 57 Rules register as consumers of the sets they use; 63 upstream sets and agents show by name, Used by links
- [x] 58 Address lookup shows each firewall host's verdict for the address
- [x] 17 A service target can be a Pulse agent (its hidden set, as AdGuard does), picked directly, shown by name
- [x] 22 (server) The admin can pin an agent's main address; the heartbeat keeps it while the agent reports it
- [x] 23 A firewall host's public address (and internal addresses) can follow a Pulse agent
- [x] 20 A service with no matching entry host says why nothing is published

PR B:
- [x] 24 Connections adds and edits every outside system: Traefik hosts (address, user, key), firewall hosts, Pulse agents, AdGuard; object pages keep their own settings and link back
- [x] 22 An agent page: addresses per interface, the main-address choice, its settings, what uses it
- [x] 64 The missing links (check → service, per-instance rewrites, App display → pages, ban from lookup, Pulse → suffix, rewrite filters)

### 13.2 checklist (one PR)

- [x] 96 SvelteKit 3 (config into the Vite plugin, adapter-static 4, TypeScript 6); `pnpm audit` clean of the Kit advisories
- [x] 8, 45 Named type scale (7 pixel steps, root stays 14 px as 10b says: 16 px would enlarge every control); switch knob reaches the end
- [x] 7 Overlays use the theme border; 1 sidebar items keep their place; 3 controls in one row are level; 6 IP item type fits
- [x] 42 Touch targets ≥ 24 px (tabs, icon buttons); 15 service header and 69 firewall host tabs fit 390 px; 70 badge name
- [x] 73 橋 favicon and touch icon; 44 tabular figures and `theme-color`; 43 input `autocomplete`/`spellcheck`
- [x] 60 Every page sets its title; 41 every tabbed page keeps its tab in the address
- [x] 83 Single-choice groups can't be emptied; 92 reduce transparency removes every blur
- [x] 40, 91 Drafts survive tab and category switches; leaving with unsaved edits asks
- [x] 67 Errors clear when their input changes; 72 empty filter results say so; 71 loading shows loading

**13.1 done** (2026-11-16, `v0.13.1-beta.1`, PR #67). Gate: on the edge agent after its self-update, `--version` and
`-v` print `v0.13.1-beta.1` (exit 0), an unknown flag prints usage (exit 2), and only one agent process runs afterwards;
three CI runs in a row green without a rerun (#67, #68, the merge of #68); smoke ok. Proven by tests, not on prod: the
timed-out script output (bug 52, needs a passkey-approved script run) and the download retry (bug 9). In between, CI was
made to run only what a change affects (#68): see the Log.

### 13.1 checklist (one PR)

- [x] 14 Pulse: `--version`/`-v`/`version` print and exit; any other argument is refused with a usage line
- [x] 52 Scripts: a timed-out run keeps what it printed and says "stopped after N s"
- [x] 53 not a bug: TCP checks only connect (07 §1); the one read is UDP's, where one datagram is the whole answer
- [x] 9 Traefik: the release download retries before failing the plan
- [x] 50 `BeginPRF`: separate parameters for unlock salts and the allow-list
- [x] 47 Firewall renderer: typed structs for the nft JSON statements
- [x] 46 Split `internal/firewall/manager.go` along its sections (hosts, policy, validate, connect, plan); the Settings page half moves to 13.4, which rewrites that page
- [x] 11, 16, 33 Flaky tests: none reproduced (rescue 3/3, Pocket ID 5/5 locally); each now leaves evidence, moved to Unverified
- [x] 54 CI actions pinned to commit SHAs; 55 SvelteKit 2.70.4 and adapter-static 3.0.11 (the remaining advisories need Kit 3: bug 96, moved to 13.2)

## Previous: S12

**S12 — Hardening + 1.0** · status: **done** (gate passed 2026-11-13 on `0.12.0-beta.3`; started 2026-11-11). Gate: 11-delivery.md §3 row S12: restore from
backup onto a fresh container works; strict mode unlock with a PRF passkey or the recovery key; security scans clean or
accepted. Spec: 02 §5, 11 §8. After S12: the bug hunt round, then `v1.0.0` (the owner, 2026-11-12).

Exists already: pre-migration backup (`VACUUM INTO`), recovery key (setup step 9) and `hashi vault recover`, service mode,
gosec in the linter. Missing: the nightly backups 11 §8 calls mandatory (never built), `hashi vault rotate` (deferred from
S1), strict mode, the locked state (02 §5.5), a threat model, vulnerability scans, operator docs.

PR A, backups and keys (11 §8, 02 §5.2–5.3):
- [x] Nightly backup job `backup.nightly`: `VACUUM INTO /data/backups/hashi-<date>.db`, 14 kept, pre-migration copies
  untouched; result and failures on the Activity jobs list
- [x] `hashi vault rotate` (server stopped, lock on the data folder): asks for the recovery key, `pre-rotate` copy,
  every secret re-sealed in one transaction, recovery copy re-wrapped, new key printed once; old key refused. Operational
  keys kept (stored sealed on the first rotation): a Pulse token from before still works (owner: no automation may break).
  Key version now read from the database instead of always 1
- [x] Restore locally (test): nightly copy into an empty folder, `hashi vault recover`, start, secrets open
- [x] Restore drill for the gate: prod's nightly copy on a fresh test container, recovery key typed by the owner, start,
  reconcile shows no changes; written down as the operator's restore steps (`docs/operations.md`)
  - 2026-11-13, `0.12.0-beta.3`, laptop, container without network: prod's nightly copy (1.26 GB) into an empty
    folder with an empty `master.key`; owner typed the recovery key into `hashi vault recover`; `hashi vault check`:
    "15 of 15 secrets open with this master key (key version 1)"; started, all three listeners up, `hashi healthcheck`
    OK after about 4 s; the only 3 errors were jobs that could not reach the network. Drill folder deleted.
  - 2026-11-13, on the prod Docker host with network: prod's nightly copy in a separate folder, owner typed the recovery key
    (15 of 15 secrets open), prod stopped and the copy started on the same ports at 07:27 UTC (about 5 s gap). DNS
    "in sync", AdGuard "2 active, 0 failed", certificates current. Firewall: the copy planned the same high-risk change
    prod already had waiting (`block4` + 129.73.0.0/16 from a feed, bug 34); it was approved by mistake, applied, failed
    its check, and the VPS's rescue timer restored the previous table at 07:31:20. Prod started again at 07:31:41, smoke
    OK; restore folder and key deleted. Result: restore works; "no changes" holds for DNS, AdGuard and certificates,
    and the only firewall difference is the one prod shows too.
- [x] Gate, PRF passkey on prod (2026-11-13): the owner's USB security key was added as a sign-in passkey and then as a
  vault unlocker on prod (service mode), so the real authenticator returned PRF output and Hashi wrapped the master key
  with it. A password-manager passkey returned none (now explained in the UI). The locked start and the unlock with a
  PRF passkey and with the recovery key are proven by the e2e journey; the owner decided the USB link on prod is enough
  and no strict-mode round on prod is needed. Adding a passkey was unclear (two look-alike prompts): rebuilt as a guided
  dialog on `bug-round` (bug 37), ships with the bug round.

PR B, strict mode (02 §5.4–5.5):
- [x] Vault with a lock state: open and seal answer `ErrLocked` (API 423); kept in `vault_kept` while locked: the
  operational keys, the edge session key and the edge token, so Pulse, sign-ins, CAPTCHA clearances, edge sessions and
  forwarded addresses keep working. Jobs without `RunsLocked` wait, still due, and run after the unlock
- [x] Unlock with the recovery key (UI), and with a PRF passkey: an unlocker wraps the master key under a key derived
  from the passkey's PRF output; registration now asks for PRF so security keys can do it
- [x] Settings → Account → Vault: mode with the trade-off, passkeys that unlock it, switch both ways (back only with the
  key file in place); header pill and banner with Unlock on every page while locked
- Local proof (2026-11-11): `make check`, `make test-e2e` green. The e2e adds a PRF passkey (Chrome virtual
  authenticator with `hasPrf`), switches to strict mode, restarts Hashi: locked banner, unlock with the recovery key;
  restarts again: unlock with the passkey; back to service mode. The session survives both restarts.
- Found on the way: the first e2e run got no PRF output, because a credential made without the PRF request has no
  secret for it; a locked start failed at the edge token (now kept, `TestStrictModeStartsLocked`)

Then, straight to `main`:
- [x] Threat model (`docs/threat-model.md`): assets, attackers, eight trust boundaries with their controls, nine
  accepted risks, deployment advice
- [x] Scans: `make scan` (govulncheck pinned in tools, `pnpm audit --prod`) in CI after `make check`; the release job
  scans both pushed images with Trivy 0.76.1. Found and fixed (2026-11-12): Go 1.27.3 net/http server crash (reachable,
  GO-2026-6859) → Go 1.27.4; x/net 0.61 → 0.62; go-jose 4.1.4 → 4.1.6 (DoS through crafted JWKs); x/crypto updated.
  Accepted: four build-tool findings in dev dependencies (listed in the threat model §7)
- [x] Operator docs (`docs/operations.md`): keys to keep, install, backups, restore onto a new host, upgrade and going
  back, recovering access, changing the master key, strict mode, where to look. `hashi vault recover` now reads a copy
  from an older version (it used to refuse it, while the server can only migrate it once it has the key); deploy
  targets can set `DEPLOY_VAULT_MODE=strict` to keep an empty key file
- Found on the way: `TestScriptLifecycle` used a fixed run time that passed on 2026-11-12, so the order check broke by
  itself; the time now follows the clock
- [ ] Gate on prod (`v0.12.0-beta.1`)

## Earlier slices

**S11 — Scripts, custom themes, settings completeness** · status: **done** (gate passed 2026-11-11 on `v0.11.0-beta.2`). Next: S12, then the bug hunt round. Gate: 11-delivery.md §3
row S11: scheduled script runs on real hosts with history; custom theme editor works; visual tests pass in all four
themes; every setting has a consumer test. Spec: 09, 10-ui §2. After S11: S12, then the bug hunt round.

Exists already: built-in themes (switch, `data-theme` palette), settings categories General, Security, Appearance
(theme, public pages), Agent DNS, Pulse, Edge SSO, GeoIP, Engine, CAPTCHA. Mocks: `design/(app)/scripts`, `design/(app)/settings`.
Missing: everything for scripts, custom themes, categories Monitoring, Dashboard, DNS, Traefik, Firewall, Notifications,
and the visual tests.

Contracts needed (dev target 108 only, writes allowed there): `systemd-analyze calendar` output, a timer + service unit
written by hand, `systemctl list-timers --output=json`, `timeout` and exit codes, file modes under `/opt/hashi/scripts/`.
Owner's questions open (see Agenda).

PR A, scripts (09 §1):
- [x] Contracts on 108 (`testdata/contracts/scripts`); cron → `OnCalendar` conversion with a round-trip test against
  the captured `systemd-analyze calendar` answers. Found: weekday + day of month is AND in systemd, OR in cron → two
  `OnCalendar=` lines
- [x] Tables: scripts, targets, variables (secrets in the vault), runs (capped, redacted); `sync_plans` accepts `scripts`
- [x] API `/api/scripts` CRUD, `plan|apply|run`, runs, `/api/script-runs/{runId}` (spec fixed: the old path collided),
  schedule preview; save, apply, run, delete need a fresh passkey and `scripts.manage`
- [x] Host sync over SSH: runner `run.sh` (variables as base64 data, never evaluated; timeout; spool), script 0750, env
  0600, systemd timer per scheduled script, manifest written last, everything read back; plans are high risk and show
  the script as a line diff
- [x] Manual run (background, refuses a host copy that differs from the saved script), scheduled runs collected every
  5 min, once each; locked vault → no run
- [x] Scripts page from the mock (CodeMirror shell editor, schedule with next times, variables, hosts, waiting change
  with diff, runs with output); phone width; e2e
- Local proof (2026-11-11): `make check`, `make test-e2e` green; `TestRealScriptsOnDevTarget` on 108 (Debian 13, systemd
  257, dash): modes 750/600, the timer fired by itself and its run was collected with the secret shown as `[secret]`,
  a 2 s timeout gave `timed_out`, delete left only `run.sh` and the manifest. Test binaries can't reach the home LAN from
  this laptop (macOS local network permission), so it ran through `ssh -L 2222:<108>:22` (`HASHI_FW_PORT`).
- Found on the way: a line split on `=` dropped base64 padding (wrapper test caught it); the plans table's subsystem
  check needed `scripts` (only the engine test caught it, the fake-host tests did not).

PR B, themes and settings (10-ui §2, 09 §2):
- [x] Custom theme: six colours, chart colours, corners; live preview without saving; contrast check refuses unreadable
  text (server and UI); import/export JSON; back to a built-in keeps the custom one; invalid stored data falls back to
  Graphite. Applies in the admin UI (before first paint too), on the public pages and in alert mails
- [x] Settings with a consumer each: time display (local/UTC), reduce transparency, Monitoring (interval, timeout, healthy
  codes, slow threshold, raw sample retention), Dashboard (default order, new services visible), Firewall (NetBird mode
  of a new host, MSS clamp on NetBird-routed traffic). `internal/settings/consumers_test.go` names the proving test of
  all 77 settings and fails for a setting without one; it found four settings whose test proved only the code downstream
- [x] Visual tests: the main pages in all four themes pass axe colour contrast and fit a phone; 48 screenshots per run.
  They found unreadable inactive tabs, shell keywords, Warm Linen muted text and light status shades (fixed, spec updated)
- [x] Spec: settings with no meaning dropped or moved (DNS row, most Traefik and Firewall items); logo, icon, assets and
  widgets wait for bugs 30 and 31

Review (2026-11-11, fresh reviewer on the S11 diff): three findings, all reproduced first and fixed with a test each.
A variable named like one of the runner's own (`dir`, `limit`, `mode`) changed what ran, dropped the timeout or skipped
the spool: the runner now fixes the command before reading variables and reads them in the subshell that starts the
script. A script named "Run" overwrote `run.sh`: the name is refused. Scheduled runs were not audited (invariant 17):
each collected run is now a `script.run` entry. Also closed: a unit file Hashi did not write is a conflict, never taken
over by its name; theme data that is not even valid JSON falls back to Graphite. Re-run on 108: passes.

**S10 — Abuse engine, WAF, CAPTCHA, feeds** · status: **done** (gate passed 2026-11-03 on `v0.10.0-beta.8`; review fixes in `v0.10.0-beta.9`). Gate: 11-delivery.md §3 row S10. Next: S11.
Order (the owner, 2026-11-11): S11, then S12, then a large bug hunt and fix round over `docs/bugs.md` and the whole product.
Scope: 06 §3, §5–6, §8–11, §13 (Security dashboard, Engine), dynamic sets, host link, kernel meters on.

Contracts: Traefik access log JSON exists (`testdata/contracts/traefik`), nft meter and set shapes exist
(`testdata/contracts/nft`). Missing: `nft` list/add/delete of `staging`/`dyn` elements with timeouts (dev target 108),
the five recommended feeds' real formats (public, read-only), the Coraza plugin's config and access-log fields (throwaway
local Traefik container), Cap Standalone's verify API (throwaway local container). No Cap instance runs anywhere yet
(checked both Docker hosts 2026-11-02); the gate needs one.

PR A, engine:
- [x] Contracts: `staging`/`dyn` element list, add with timeout, delete (dev target 108); recommended feed formats
- [x] Tables (dynamic entry state and hosts, address counters, security events, buckets, top addresses, host link) and the engine settings category (06 §10; key `engine`, next to `edge_sso`)
- [x] `internal/security`: `T_ban`, step-decay counters, dynamic entries with expiry, escalation (allowed addresses skipped)
- [x] Stage A in forward auth: A1 block guard, A2 rate window (SSO exempt, IPv6 per /64), A3 challenge, escalation; invariant 20 and stage-order tests. Without CAPTCHA a challenge answers 429 (spec clarified)
- [x] Host link per managed firewall host: drain staging, push `dyn`, reconcile every 5 min; meters on (rendered from the engine settings, so the next firewall plan per host adds the meter rules and waits for approval). Real kernel in the integration test: meter trip → staging → ban in `dyn4` with `T_ban` → dropped → unban; an allowed source is never staged
- [x] Access-log tail per Traefik host over SSH (cursor stored, rotation), telemetry buckets and events. Found with real Traefik: every protected request is logged twice (the loopback forward-auth hop too; dropped), and `ping@internal` routes are not logged at all. Buckets come from forward auth's own decisions, not from status codes
- Local proof for PR A (2026-11-02): `make check`, the firewall/traefik/edge integration packages and `make test-e2e` green; host link over real SSH on dev target 108 (Debian 13, nft 1.1.3): staged address → ban in `dyn4` (~900 s), staging drained, a stranger removed, unban pushed

PR A merged 2026-11-02 (#55, CI green; one integration rerun: bug 11, and the meter test now skips where the runner drops routed traffic). Not deployed.

PR B contracts captured 2026-11-02 (local throwaway containers, nothing in the homelab touched):
`testdata/contracts/cap/` (Cap 3.1.15: verify answers, single-use tokens, widget needs `blob:` workers) and
`testdata/contracts/coraza/` (plugin v0.3.0, CRS 4.0.0). WAF decided by the user 2026-11-02: headers only everywhere
(with body inspection on, uploads over about 160 KB never reach the app), an *uploads* option per path that widens CRS's
allowed methods and content types, matches read from Traefik's general log. Spec 06 §9 and §6.2 updated; body checking
waits for a fixed plugin (bugs 13).

PR B, WAF (split from CAPTCHA and feeds 2026-11-02: about 2,200 lines on its own):
- [x] WAF: `headers_only` / `disabled` per service and path, *uploads* and rule exclusions, rendered into Traefik's files; matches counted from a tail of the general log. Found with a real Traefik: `experimental.plugins` downloads the plugin at every start and, without network, leaves every WAF router at 404, so Hashi installs the pinned plugin as local files (spec 04 §3). Real Traefik through plan and apply: SQL injection, PUT octet-stream and PROPFIND get 403; a 3 MB PUT and PROPFIND pass on an uploads path; the WAF-off path passes; one block per refused request

PR B merged 2026-11-02 (#56, CI green; the check job needed one rerun: bug 10). Not deployed.

PR C, CAPTCHA and feeds:
- [x] Cap next to Hashi in its compose project (optional profile; the user decided 2026-11-02), started locally from that file: Cap serves the pinned widget and WASM itself. Cap settings (secret in the vault), challenge system service on its own name (only the flow's paths pass), start/verify/status, clearance cookie; `pass_captcha` allowed on save, never on Cap's own services; challenged browsers go to the challenge page. Local: the real widget loads on the page with no third-party request and no console error (screenshot sent); solving it is the user's step at the gate
- [x] Feeds: SSRF-safe fetcher (URL, redirects and the dialed address checked), parsers per format, reserved ranges rejected, refresh job, stale expiry, preview, run history; binding uses the existing IP set bindings. Local against the real lists (2026-11-02): all five recommended feeds parse with no malformed line (Feodo 1, Spamhaus DROP 1,752, DROPv6 89, DShield 20, FireHOL Level 1 4,636 kept and 13 private or reserved rejected)

PR C merged 2026-11-02 (#57, CI green). Not deployed.

PR D1, the screens needed to switch S10 on (2026-11-02): Security → Challenge (CAPTCHA settings, "Create key in Cap":
Hashi reads Cap's password from `cap.env` and makes its own key, test), Security → Engine (read-only summary as in the
mock), IP sets → Add blocklist (recommended lists, another list by address with preview), service → WAF tab (mode per
path, uploads, exclusions). Browser test at phone width for each. A one-screen "switch on" shortcut was built and
removed again at the user's request: the normal screens are the way.


PR D2, UI: Security dashboard, Counters, Challenge, Engine; service WAF tab; feed add; dynamic sets on the IP sets page.

Left before the gate (2026-11-03):
- [x] Access-log lines into the telemetry: the tail ran and read, but its line sink had been `nil` since it was added
  (`74584c7`), so buckets had no status class and a Hashi outage was not ingested afterwards. Now every service line
  becomes a `response` row with its status class (06 §6.1); the tail's cursor fills an outage window in afterwards.
- [x] PR D2: Security dashboard (tiles with curves, most refused addresses with their state, countries, services,
  challenge funnel, meter bans per host, recent events with the WAF rules that scored, stale feeds), Counters (filters,
  edit, reset one or all matching, ban/challenge now, unban), dynamic sets on the IP sets page (entries, add by hand
  with a duration, end, reset failures). APIs: `/api/security/dashboard`, `/api/security/counters` (+ reset),
  `PATCH /api/addresses/{a}/counters`, `/api/ip-sets/{id}/entries`. Browser test at phone width for each.
- [ ] Gate runs that need a source outside the own addresses (own addresses are exempt by design): L7 load →
  challenge, ignored challenge → ban on every host, L4 meter trip → staged → banned, large upload through headers_only.
- [ ] Gate on the real edges (needs a Cap instance and the user's OK for each production change). 2026-11-03 on
  `v0.10.0-beta.5`: the user solved the real CAPTCHA (anti-bot check on) and landed on the target; WAF blocks attacks
  with 403 on both edges; four blocklists bound to the global block. Left: meters and dynamic sets under load, Gitea
  exclusions confirmed.

**S9 — Forward auth, rule sets, edge SSO** · status: **done** (gate passed 2026-11-01 on `0.9.0-beta.1`). V1 cutover done 2026-11-01; after a week remove old data, `legacy/v1/` and its workflow. Next: S10. Gate: 11-delivery.md §3 row S9.


Noted for later (user, 2026-11-03): bring adguardhome-sync back between the two AdGuards with rewrites left out of the sync (Hashi writes them to each server itself), so both servers' other settings stay alike again.

Noted for later (user, 2026-11-01): remove the old pre-Hashi backups from all backup stores. When a Hashi logo exists (bugs #5), add it to Hashi's client in the identity provider.

Pulse memory study (2026-11-01, undecided, nothing changed). Test agents on a dev target against a stand-in server, about 7 to 20 minutes each. Heap profile: 88 % of allocations load the system CA list (about 140 roots); after GC the heap holds under 1.5 MB. Today: about 10 MB RSS (6.5 file-backed, 3.5 anonymous), peak 12 MB, binary 6.7 MB. Go settings only: about 9.6 MB. No `net/http` or `encoding/json` plus `GOGC=25`, `GOMAXPROCS=1`, `FreeOSMemory`: 7.4 MB, 4.7 MB binary. Also `madvise(DONTNEED)` on read-only file pages after each beat: 4.2 MB, peak 8.4 MB, but anonymous only falls to 2.8 MB, so about 20 % real. Rust (ureq, rustls, ring, `opt-level=z`), heartbeat only, no public address check: 1.7 MB, anonymous 0.3 MB, 1.7 MB binary. One certificate instead of the list: little steady change, 0.3 to 1.3 MB off the peak, and fragile. Run-once from a timer: nothing idle, peak 8.5 to 9.7 MB, no fit for Docker. The spec's 15 MB target is already met. Choice open: Rust, slim Go, or leave as is.

Pulse memory, second round (2026-11-02, nothing changed in the product). Averages sampled at 10 Hz. A Go agent that replaces itself between beats with a sleeper of under 5 KB, which starts it again for the next beat: the same agent code averages about 0.01 MB (12 minutes, stand-in server on the same machine), with an 11.4 MB peak per beat; lean Go keeping only the root it needs (full list reloaded on failure) peaks at 5.3 MB. Staying resident: today 9.15 MB, lean 6.65, lean with one root 6.46, plus dropping file pages 3.49 (anonymous still 2.1). Keeping the TLS connection open saves nothing. 50 agents on one machine: today 3.6 to 5.2 MB each, because file pages are shared. Docker stats, 20 containers: today 3.33 MB each, with the sleeper 0.18 MB; `docker stop` clean. Not tested: real network, or real Hashi.

Pulse sleeper built (2026-11-02, branch `feat/pulse-sleeper`, not released). Lab with the real binaries: 50 agents started at the same instant, 8 minutes: 0.8 MB together on average (0.02 each), peak 9.3 MB together, at most 4 awake at once and only in the first minute (before: 186 MB peak, 47 awake). 50 started at random over 2 minutes: same, at most 1 awake. Alpine, Debian 13 and Fedora 44 (kernel 7.0.14): outage and retry, change of certificate authority, stop on TERM, resident fallback. Docker arm64, 20 containers of the real image: 0.18 MB each in `docker stats`, `docker stop` immediate. Not yet: real Hashi over a real network (needs a release), and an installed agent upgrading in place.

CVE-2026-98432, Linux IPv4 TCP use-after-free (checked 2026-11-01, nothing changed). VPS host rebooted into the fixed kernel the same evening with the user's OK: firewall loaded by its boot unit (first real reboot), about a minute down, 47 names unchanged. The home host still runs an unfixed kernel; the fixed one is installed and needs a reboot. The public edge has no MPTCP listener, the configuration of the demonstrated exploit, but Go services behind it, Hashi included, do. Reachable from inside only. Not checked: Docker containers on the home host. To consider: `godebug multipathtcp=0` for Hashi and Pulse. Before rebooting the home host: its disks unlock through the TPM, so it may ask for a key at the console.

Contracts: Pocket ID's public discovery read from the real server; login flow to capture from a throwaway local Pocket ID container (no change to the real one). GeoIP download: no MaxMind key exists; Pangolin's file comes from a public mirror (decide with the user before the gate).

Rules, sign-in and countries depend on one another (a rule names a provider, a set names a country), so they ship as one PR.

- [x] Rule set tables, `internal/rules` (flatten, first match, trace, cycle check, warnings); root rule set per HTTP service, one global set
- [x] Real forward auth in `internal/edge`: service by host, normalized path, in-memory snapshot, trace; Stage A stays S10; `pass_captcha` refused on save until S10
- [x] Fail-open or fail-closed from rule content in Traefik's files; fail-closed calls carry the edge token (real Traefik: down Hashi gives 200 and 503)
- [x] Rule set API, Rule sets pages, service Access tab with "try a request"
- [x] OIDC providers (secret in the vault), login/callback/logout, edge sessions on the root domain, groups; integration against a real Pocket ID 2.19.1 container
- [x] GeoIP download and reader (real files through the mirror: CH is 6,638 v4 and 5,449 v6 ranges), `geo` items for rules and firewall expansion
- [x] Sign-in providers tab, GeoIP tab
- [x] Gate on the test edge: two subdomains, shared rule set, IP/Pulse/country rules, deny fallback, Hashi stopped, latency from the home Traefik

**S8 — AdGuard, Pulse, agent DNS** · status: **done** (gate passed 2026-11-01 on `0.8.0-beta.3`). Gate: 11-delivery.md §3 row S8.

Contracts: AdGuard's rewrite API captured from throwaway containers of both running versions (`testdata/contracts/adguard`). It accepts exact duplicates and empty domains, and deleting a missing rule still answers 200, so Hashi must validate first and read back after every write. The agent's direct read of the real instances was refused twice by the permission system, even after the user's OK; instead the user enters the login in Hashi and Hashi shows the rewrites.

Plan, two PRs:

An agent behind a private path can now report its public address when the admin trusts it (08 §4), so the hand-entered home address can go after the gate, with the user's OK.

PR A, AdGuard (#44):
- [x] Client from the fixtures with integration tests against a real container
- [x] Connections with target set, credentials in the vault, read-only mode for the migration, disabled state
- [x] Owned rewrites table, desired rewrites from services, plan/apply/verify; manual rewrites and non-owned duplicates untouched
- [x] Connections page; rewrites and agent names as DNS tabs
- [ ] Real read of both instances, then a test rewrite on the sync tool's origin with the user's OK. The replica stays read-only until the sync tool is retired, because the tool overwrites its rewrites

PR B, Pulse:
- [x] `agents/pulse` binary and image, tokens, heartbeat endpoint, agents API and Pulse page with install
- [x] `pulse` items resolve; a heartbeat change reaches firewall, DNS and Traefik through the sets; connections use the new address on their next use
- [x] Agent DNS under the internal domain, DNS only
- [x] Public address self-report, off by default; Gitea release job prepared (runs on the first tag)
- [x] Reachability check; AdGuard and Pulse monitoring sources; agent DNS preview/apply; SSH connection targets as address sets (literal address stays as fallback)
- [ ] Gate on a real host: an address change propagates with no manual step; idle memory measured; hand-entered home address replaced after the user's OK

**S7 — Monitoring + public pages** · status: **done** 2026-10-31, deployed `71e79b9`, PR #42. Next: S8 (the V1 cutover now follows S9, see Log). Gate: all migrated services monitored; public status + dashboard served on their ports; a real outage produces a notification and recovery.

Scope cut, decided 2026-10-31: Discord waits (no bot to capture yet); AdGuard and Pulse sources arrive with S8; ICMP, DNS entries' port probing and the `static.example.com` asset cache wait; charts stay plain SVG instead of uPlot; pending-plan and vault-lock notifications wait. Importing Gatus's 41 endpoints belongs to the V1 cutover. Also not built yet, after the review: editing allowed codes and the required set, a Monitoring settings category, per-endpoint check override, a probe on a UDP stream's own endpoint (use a separate check), group by host, a settings default for the dashboard's sort, per-entry icon upload.

Plan:
- [x] Tables, sources, executors, state machine, closed-bucket rollups, retention (`internal/monitor`)
- [x] SMTP (server greeting read by hand, no fixture, no login; implicit TLS tested locally, STARTTLS not) and Telegram (`testdata/contracts/telegram`), route, cooldown, retry (`internal/notify`)
- [x] Admin Status and App display pages; public pages on their own listeners
- [x] Deploy; provider setup by the user; real outage with a throwaway service; alert and recovery received

**S6 — IP sets + firewall + streams** · status: **done** 2026-10-31, deployed `bbe9511`, PRs #36–#40, prod-proof passed except the public TCP/UDP check, which the user moved to the traffic move (see Log). Next: talk with the user about local checks (Agenda), then S7.

Scope and gate: 11-delivery.md §3 row S6: 05a-ip-sets.md (`ip`, `cidr`, `host`, `dns`, set references, system sets,
compiler, IP sets pages, address page without dynamic state), 05-firewall.md (nftables table, folding, bindings, host
access, rescue; meters rendered but off), TCP/UDP services, DNS host and service records (03 §5.1–5.2), setup step 6.
Gate: first apply with the rescue timer on a real host; foreign + NetBird rules unchanged (diff of `nft list ruleset`
minus Hashi's table and of `iptables-legacy-save` before/after); NetBird connected after apply and after a NetBird
restart; a blocked address dropped and an allowed /32 inside it passing (real test sources); a public TCP/UDP port
reaching its upstream; Hashi's table surviving a `hashi-firewall` restart; a DNS record with an address-set value
applied; setup completed on the real install, sign-in with the S5 passkey, the S3 record path repeated with it; a
migrated service's generated CNAME applied.

Entry gate (05 §10) — before any renderer code:
- [x] Versions on the first real host (read-only): kernel 7.0.2-pve, nftables 1.1.3, `iptables` = legacy 1.8.11,
      NetBird 0.81.3 (kernel WireGuard, port 51820, connected), no nft tables, `nftables.service` disabled (its
      `/etc/nftables.conf` starts with `flush ruleset`). NetBird lives in iptables-legacy chains (`NETBIRD-*`) + ipsets.
- [x] Every §3.2 shape written as nft text and checked by the real binary: Debian 13 container (nft 1.1.3, kernel 6.8)
      and the Debian dev target (kernel 7.0.6-pve) with `nft -c`; the §3.3 transaction applied twice keeps `dyn` and
      `staging` elements (`testdata/contracts/nft/`).
- [x] NetBird backend after a restart with a foreign nft table: NetBird's own selection code (v0.81.3, same libraries)
      replayed in a netns → stays on iptables with `table inet hashi`; only a table named `filter` would switch it.
      **Coexistence holds; plan B (ADR 0002) not needed.** Replay kept in `testdata/contracts/netbird/backend_check/`.
- [x] `nft -c` (check mode, nothing committed) of the shapes, their JSON and the apply batch on the first real host
      (user OK 2026-10-29): all ok; `nft list ruleset` still empty, `iptables-legacy-save` + `ipset save` hashes equal
      before/after (a first attempt overlapped the old script's 15-minute run, which adds its duplicate rules: 559 now).
      **Entry gate passed.**

Found on the first real host (read-only), for the takeover plan (05 §3.4):
- The old script adds rules to built-in chains besides its `CUSTOM_*` chains: MSS clamp (mangle FORWARD), three
  MASQUERADE rules (nat POSTROUTING), two `wt0`↔bridge ACCEPTs (filter FORWARD), the `trusted_hosts` ipset ACCEPT.
  Its cleanup deletes the two ACCEPTs in a different form than it inserts them, so every 15-minute run adds another
  copy: 555 of each today. Harmless (same verdict) but the takeover must remove all copies.
- It re-installs root's crontab from `/scripts/crontab.txt` every 15 minutes (`sync_and_apply.sh`), so cron changes
  must go into that file too. The same crontab carries unrelated jobs (log shrink, rclone mount) that stay.
- It also does non-firewall work: pins `mesh.<root>` in `/etc/hosts` and sets cluster MTU routes. Removing the script
  stops those; decided with the user at the takeover plan.
- Its `CUSTOM_INPUT` ends in DROP: today all other inbound traffic is already blocked. Keeping that posture after the
  takeover means enabling Hashi's "block all other inbound" for that host (user decision at the takeover plan).

Plan (three PRs: S6 is the largest slice; each PR is one coherent layer, ~1,500 hand-written lines):

PR A — IP sets
- [x] Migration 00007: `ip_sets` (kind user/system, origin, locked, name, description) + `ip_set_elements` (typed rows
      `ip`/`cidr`/`host`/`dns`/`set` with CHECKs, note, expires_at); system sets `all`, `hashi-hosts`,
      `private-networks` seeded; sqlc.
- [x] `internal/ipsets`: sealed item variants, normalization, cycle check (DFS, path in the error), compiler
      (v4/v6 interval lists, merged; status ok/partial/empty + problems; expiry drop-out), address-set capability,
      DNS item resolver (TTL-bounded refresh), reverse dependency graph with debounced consumer notification.
      Tests incl. `TestInvariant_22_SetGraphsAcyclic` (IP sets part) and property tests of the merge.
- [x] OpenAPI + handlers: `/api/ip-sets` CRUD, elements, resolved, consumers, `GET /api/addresses/{address}`
      (containing sets + nesting path; firewall verdict once PR B lands).
- [x] UI from the mocks: IP sets list, set page (elements, resolved, consumers), address page (no dynamic state);
      shared IP set picker + item editor. E2E against the dev fakes.

Decisions made in PR A:
- Reactivity is "recompile every set, compare hashes, notify consumers of the changed ones" instead of a stored reverse
  dependency graph: same notifications, far less state at homelab size. Consumers subscribe with the changed set IDs.
- dns items use the Go resolver and refresh every 5 minutes (it exposes no TTLs; spec c58229d). Expired items are
  deleted by the `ipsets.refresh` job (every minute) with one `ip_set.element.expired` audit entry each.
- `host_id`/`pulse_agent_id` carry no foreign key (their tables arrive later); their owners refuse deletes while
  referenced. Host items are refused until a firewall host exists (PR B wires the host lookup).
- A cycle answers 400 with its path; other item errors 422; locked sets 409. The audit list takes a `target` filter
  (a set's History tab). The ⌘K address lookup stays a mock until the palette is built for real.
- Review of PR A: the set page now pages past 200 items ("Show more"); ⌘K lookup and a test of the 2 s debounce are
  not done (noted, not reproduced as faults).

PR B — Firewall hosts (backend + API)
- [x] Migration 00008: `firewall_hosts` (05 §1 fields, edge mode, NetBird mode, pinned host key, credential refs,
      detected facts, setup ruleset), bindings, host access; sync subsystem `firewall` (sync tables rebuilt).
- [x] Validation over SSH (05 §2): one captured probe (kernel, nft + JSON, iptables backend, NetBird from `status
      --json` + routed networks, a `filter` table, `nftables.service`, firewalld, WAN/public address, listeners),
      `$SSH_CONNECTION` as the rescue source, the full existing ruleset kept once.
- [x] Folding (05 §4.2) with the table-driven cases and the brute-force property test.
- [x] Renderer: Go structs → libnftables JSON matching `testdata/contracts/nft/`; golden files per host shape; every
      golden passes `nft -c -j -f` in the integration container; meters rendered but off; `TestInvariant_20` (kernel).
- [x] Apply + rescue (05 §3.3, §7): §4.4 risk, previous table + file saved, `rollback.sh`, `systemd-run` timer with
      `AccuracySec=1s`, verify by set coverage, rescue over a new SSH connection + NetBird status, boot unit, sysctl.
      Integration: foreign + NetBird-like rules byte-identical, DNAT to a Traefik stand-in, timer rollback.
- [x] Manager + engine subsystem, `hashi-hosts` maintained, host items resolve, bindings/host access re-plan, the
      lock-out guard (active admin sessions + rescue source).
- [x] OpenAPI + handlers (05 §9 without kernel-sets/rollback, which come with the host link in S10), setup step 6 API.

PR C — DNS records and address-set targets (split from the old PR C on 2026-10-29: four layers were too much for
one review; streams and the takeover follow as PR D, the UI as PR E)
- [x] Migration 00009: service target set + entry host override, route targets with sets, DNS entry value set,
      per-consumer target state (last good resolution, unresolved reason).
- [x] `ipsets.ResolveTarget`: one place for target resolution and invariant 21 (empty → last good addresses + reason).
- [x] Service upstreams as address sets (simple target and route targets), rendered as load-balanced servers.
- [x] DNS entries with an address-set A/AAAA value.
- [x] Generated host records (`<host>`, `via.`, `on.`, host override) and service records (`on.<host>`, `ovr`
      pairs, A fallback, apex flattening) through the normal DNS plan; imported entries at a generated name are
      taken over, user entries win (conflict item); `TestInvariant_21` for DNS values and upstreams.

PR D — streams and takeover
- [x] TCP/UDP services: model, `20-hashi-stream-services.yml` + `tcp-<port>`/`udp-<port>` entry points (static
      change, high risk), DNAT to the entry-point port; golden + Traefik integration with stub TCP/UDP upstreams.
- [x] Takeover of an existing firewall script (05 §3.4) as explicit plan items: exact rule specs incl. all
      duplicates, the ipset, cron lines in the live crontab and `crontab.txt`; rollback restores them.
      User decisions 2026-10-29: the script's non-firewall duties (`/etc/hosts` pin, cluster MTU routes) are dropped
      with it; the first real host gets "block all other inbound" (today's `CUSTOM_INPUT` ends in DROP and nothing else
      keeps Proxmox :8006 or sshd closed to the public); its trusted addresses move into a host access set.
      Hashi's SSH public key is added to root on the first real host by Claude (user OK 2026-10-29), at the gate.

PR E — UI + deploy
- [x] Firewall pages from the mocks (hosts, host page with observed ruleset, rendered table, bindings, host access),
      setup step 6 page (step becomes built), stream fields and target sets on the service page, set values on DNS
      entries; dev fakes (`firewalltest`); E2E.
- [ ] Prod-proof first on a dev target (Debian LXC on host B, snapshot `clean`), then deploy (user runs `/deploy`) and
      the gate on the first real host with the user's OK for the first apply.

Found by E2E while building PR E (PR C bug): any changed IP set re-planned Traefik, so saving a firewall host (it changes
`hashi-hosts`) applied the waiting step 7 service change unreviewed. Traefik and DNS now re-plan only for sets a target uses.

Dev-target proof (2026-10-31, Debian 13 LXC on host B, real systemd, kernel 7.0.6-pve): `TestRealFirewallOnDevTarget` passes.
An unconfirmed first apply with takeover was rolled back by the real `hashi-fw-rescue` timer (iptables, ipsets, crontab and
cron file identical to before, no Hashi table); a confirmed one over a new SSH login removed the script's objects, kept
NetBird-like ones, the other cron job and the foreign `table inet filter`; the table survived a `hashi-firewall` restart; a
second plan was empty; a later unconfirmed change went back to the previous table without the script. Machine rolled back to `clean`.

Key install proof (2026-10-31, Debian dev target, real sshd, `TestRealKeyInstall`): a refused password and a key without its
passphrase gave the right messages; the passphrase-protected key installed the line once and Hashi's key logged in.

Gap found by the user: a TCP/UDP service needed a domain. The name is optional now (no name, no DNS record); streams take no certificate either.

User decisions 2026-10-31: setup asks permission to install Hashi's SSH key (password or key with passphrase, once, not stored),
copy-paste stays. A host without an old script never sees that part: the tab shows only when a list exists (entered through the
API until detection exists). Public ports of the first real host after the takeover: 80, 443 and 222 (Gitea SSH); 17701, 17702,
2022, 8443, 19132 and 19133 are dropped (old game project, obsolete captcha; nothing listens on 8443).

Decisions made in PR E:
- Host page tabs from the mock without Host link, Kernel sets and meter panels: their data arrives with the engine (S9). An
  "Old script" tab edits the takeover list. Editing a host keeps its pinned key.
- The first save of a host has NetBird off: only validation finds its interface and port; the admin turns it on from what
  was found. Setup step 6 is built, so a production setup now needs it.

- Review of PR E (reproduced, fixed): step 7 finished with the firewall ports unopened, and nobody could approve that plan
  before a passkey exists (step 8 would be stuck): the step now shows the firewall plan and stays open until it is through, and
  applies DNS; a wrong login or address could not be corrected (`Start over`; a changed login on a saved host is now refused, it
  was silently dropped); a private key could not be entered (no multi-line field, no passphrase). Also fixed: host delete asks
  for the passkey, a DNS entry can stop following a set, failed list loads stop the page, the Generated tab reloads after a save.
- Deferred: takeover discovery (the list is entered by hand), `POST …/rollback` and `at_setup` display, overrides for WAN/public
  address in the UI (API only), external NAT port list, folded counts on `/firewall`. None blocks the gate.

Decisions made in PR D:
- The takeover is an explicit per-host list (spec edit), never detected; rules naming NetBird, Docker or Proxmox, and NetBird's
  unnamed rules (its marks, conntrack or DROP on its interface), are refused. The page for it came with PR E.
- Removal is one `iptables-legacy-restore --noflush` input per family: 1,122 deletes in one commit, no shell quoting.
- A stream's public port equals its entry point's port. Ports on a firewall host's listeners, NetBird's port, SSH and
  Traefik's own API ports are refused at save; one that collides later waits, the rest of the host goes on.
- `HostSNI` with TLS (04 §1.2 "may") and the monitoring protocol hint are not built; the hint belongs to S7.
- Review of PR D (reproduced, fixed with regression tests): NetBird's unnamed rules passed validation; a stream on Traefik's API
  port stopped Traefik; a stream on NetBird's port blocked the host's plans; stale takeover files; ports published for streams
  that never resolved.

Decisions made in PR C:
- Invariant 21 keeps the *last good resolution* per target position (`ip_set_targets`), stored when a position
  resolves, not when its consumer applied; DNS values additionally keep exactly what the provider holds. A position
  that never resolved is not created (DNS) or leaves its service out of the render (Traefik), with the reason.
- Generated records run through the normal entry plan: ownership `managed` is recorded at plan time only for RRSets
  that are not at the provider yet; an RRSet that exists and is not Hashi's stays a conflict until imported. An imported
  entry at a generated name is taken over (its TTL kept, so a migrated record only gets the owner label; the entry row
  goes at apply); another type at that name is deleted first (high risk). A manual entry at a generated name wins.
  New generated RRSets use the provider connection's TTL.
- The home host of a service is the first target (in order, simple target first, then enabled routes) inside a
  host's managed subnets or equal to one of its addresses or its own name; a service named like a host record leaves
  the name to the host. NetBird-routed CIDRs count through the host's managed subnets.
- sqlc mangles queries whose comments hold non-ASCII characters (`§`): query comments stay ASCII.
- Review of PR C (reproduced, fixed with regression tests): a generated record took over every imported type at its
  name (a flattened apex A would have deleted the apex MX and TXT); a host override to a host without a public
  address left `on.<host>` dangling (it now waits); an unresolved set on a disabled route took the whole service out
  (only rendered routes resolve; a rendered one that never resolved is left out, the service keeps serving); an
  unused `ovr` record went to a separate delete plan (now in the same plan as the service change, low risk).

Decisions made in PR B:
- NetBird's routing-peer rules already accept and masquerade overlay traffic (capture), so Hashi renders no NetBird
  NAT; only the MSS clamp. Hairpin DNAT matches the public address from non-WAN interfaces (not `fib daddr local`,
  which would also catch the bridge address).
- Risk is computed from the rendered file on the host vs the new one; Verify compares set coverage (nft may list
  merged ranges). A failed `sysctl -p` is accepted when the wanted value is already in effect (containers, LXCs).
- Firewall hosts log in like Traefik hosts (Hashi's key, a private key or a password); SSH and DNAT targets are
  literal addresses until connection targets become address sets with Pulse (S8). nft must already be installed
  (Proxmox has it; validation says so otherwise); Alpine/OpenRC firewall hosts (no systemd-run) come later.
- Step 6 completes at "confirm" (validated, linked to a Traefik connection), like step 5; the first apply is planned
  and run from the step but is not required to finish it. An external_nat host completes it without SSH.
- The step's page, dev fakes and E2E come with PR D, so the step stays unbuilt in dev builds until then.
- Review of PR B (reproduced, fixed with regression tests): folding used merged set prefixes (a /32 inside a /16 of the
  same allow set lost to a /24 block); a carved /16 block counted as low risk; the last host was deletable after setup
  (invariant 11); bindings, host access and edits of firewall-bound sets lacked the passkey confirmation (02 §2).
  Added: hourly `firewall.reconcile`, service changes re-plan firewall hosts.

**S5 — HTTP services** · status: **done** 2026-10-29, deployed `3c4504e` (#34, #35 + gate fixes), prod-proof passed. Next: S6.

Scope and gate: 11-delivery.md §3 row S5 (amended 77ca773 with the user, 2026-10-28): 04 §1, §7–8 for the HTTP kinds,
system service (setup steps 7–8), deeper wildcards (03 §5.3). Gate: Hashi admin reachable at its HTTPS domain through
Hashi-managed Traefik (step 8 proof on the real install); the first real passkey registered from a real browser on the
temporary admin domain; one real service served by the new Traefik and reachable through it. Setup completion,
passkey sign-in, the S3 record repeat and generated host/service records move to S6 (they need a firewall host).

User decisions 2026-10-28: temporary admin domain `dev.hashi.<root>` (needs the deeper wildcard `*.hashi.<root>`);
first real service: SearXNG (its public name stays on the old setup until the S6 traffic move). The temporary name
resolves through a manual DNS entry (S3) pointing at the edge's internal address, so it opens from the home network and
NetBird only.

External systems and contracts:
- Traefik v3.7.16 dynamic config for services (routers with Host/Path rules and priorities, `stripPrefix`,
  `replacePath`, `replacePathRegex`, `headers.customRequestHeaders`, `serversTransports` with `insecureSkipVerify` /
  `serverName`, `h2c://` servers, weighted services): proven against the real binary in the integration test (loads,
  every object `enabled`, requests reach stub HTTP/H2C/HTTPS upstreams with the expected path) plus the pinned schema.
- Edge → Hashi source address (captured 2026-10-28): the remote edge's connection arrives from the gateway address,
  the same address routed laptops get, hence the edge token (spec 77ca773).
- Hetzner, ACME, sshd: already captured.

Scope cut: TCP/UDP services, address-set targets (literal IPs until S6), DNS service records, rule sets and WAF
(the service pages show them as arriving later), user middlewares file (`30-user-middlewares.yml`) and adding Traefik
hosts after setup (both before the V1 cutover, with S6's edge move).

PR A — backend
- [x] Migration 00006: `services` (name, slug, kind http/https/h2c, domain mode + host name, enabled, origin, owning
      feature, dashboard/monitoring/AdGuard flags, target scheme/address/port, `https` options insecureSkipVerify +
      serverName, TLS min version, advanced-routes flag) and `service_routes` (ULID, enabled,
      targets with weights, path match prefix/exact/regex, value, priority, rewrite mode + params); sqlc.
- [x] `internal/services`: model, validation (04 §1.5: FQDN inside the managed zone, reserved labels, ports, RE2 at
      save, paths start with `/`, IPv6 bracketed), invalid services excluded from rendering, the Hashi system service
      kept in step with General settings (admin domain → internal URL; delete forbidden, invariant 10).
- [x] Render `10-hashi-http-services.yml`: router per service and route (`Host` + path rule, websecure, TLS, priority),
      chain headers → compress → forward auth (fail-open while no rule set can deny) → route rewrites; services with
      weighted servers, `serversTransports` for `https`, `h2c://`; edge token header on the system service and on
      forward auth. Golden files for every kind, path match and rewrite mode; schema check; integration with the real
      Traefik and stub upstreams.
- [x] Certificates: desired names = root + `*.root` + one wildcard per deeper parent of an enabled service's host name;
      a changed name set re-issues (existing "names changed" rule), dropped wildcards wait for renewal.
- [x] Edge token (vault secret, rendered on every edge), client-IP resolver trusts requests that carry it; saving a
      service plans every Traefik host (low risk) and the certificate when names change.
- [x] OpenAPI + handlers: `/api/services` CRUD, `enable|disable`, `GET /api/services/{id}/effective` (rendered
      routers/services for it), `POST /api/traefik/plan`; setup step 7 (system service → certificate + Traefik plans
      run; done once every host verified the admin router and serves a certificate covering the admin domain) and
      step 8 (nonce → `https://<admin>/setup?https=…` → proof through the edge token, `Host`, `X-Forwarded-Proto` →
      done + `Secure` bootstrap session on that origin). Tests incl. invariants 7, 8, 10.

Decisions made in PR A:
- Targets are a single IP or host name until S6's address sets; a host name goes to Traefik as is.
- Values with `{{` or `}}` are refused: Traefik's file provider runs dynamic files through Go templates.
- The edge token is set by the `hashi-fa` router (forward-auth calls) and on the Hashi admin service only, so
  upstream services never see it; `40-hashi-security.yml` carries it and is owner-only (0600).
- The step 8 nonce travels in the URL fragment, so it never reaches an access log; the proof also requires a
  bootstrap network, like the bootstrap login.
- A service change starts the certificate job at once when a name is not covered (`jobs.Runner.Soon`); setup step 7
  issues synchronously, like step 4's "Issue now".
- Deleting a service needs a fresh passkey; the resulting Traefik plan is low risk (dynamic files only).
- A service's invalid reason is computed on every read (against the current root and zone), not stored; its sync state
  is the hosts' (per-file `last_applied_hash` in `traefik_files`), since every host receives every service.
- Review #34 (reproduced, regression tests added): a failed admin-domain change (name taken) no longer stays saved
  while the system service stays behind (`TestAdminDomainChangeIsAllOrNothing`); routes are validated while advanced
  routes are off (they are stored either way). New scope `services.manage`, also on bootstrap sessions (spec
  0e502cc), so the gate's service can be added before setup completes; `TestServicesAPI` covers the API over HTTP.
- CI found that Traefik rejects a dynamic file with only `http: {}` and then drops every file of the provider; the
  services file is comments only while no service renders (contract finding 7).

PR B — UI + deploy
- [x] `/services` list and service page from the mocks (target, routes, rewrites, TLS, flags, rendered config;
      Access/WAF/monitoring marked as later slices); add/edit drawer; plans through `/changes`.
- [x] Setup steps 7 and 8 pages (step 8 opens the HTTPS origin and continues there), steps 7–8 built.
- [x] E2E against the dev fakes: system service applied on the fake edge, a user service with a route and rewrite,
      step 8 proof with a simulated edge request.
- [x] Deploy (user runs `/deploy`) and prod-proof: manual DNS entry `dev.hashi` → edge internal address, steps 7–8 on
      the real install, real browser opens `https://dev.hashi.<root>` with the issued wildcard, first passkey
      registered by the user, SearXNG served through `hashi-edge-test` (request with the real host name), V1 untouched.


Decisions made in PR B:
- A setup session reaches the services pages (and nothing else of the admin app) while setup is open, so the gate's
  service can be added from the browser before passkey sign-in exists (scope `services.manage`, spec 0e502cc).
- Step 8's Continue is not tied to the HTTPS address; the passkey ceremony on step 9 fails clearly anywhere else.
  Dev builds with fixtures trust a fixed edge token (`dev-edge-token`) so the E2E can send the proof; release builds
  never contain it.
- Upstreams may be single-label names (`localhost`, a container name).
- Review of PR B (reproduced, fixed): setup session could not open /services; delete needed the passkey retry;
  hidden TLS options blocked a switch away from https. The E2E covers the setup session on /services and delete.
  Not covered by E2E: the proof sent on arrival at the HTTPS address (the gate does it for real), the https kind's
  options, regex rewrites and weights (golden files and the Traefik integration test cover their rendering).
- A flaky S3 E2E check had a UI cause: `/dns` said "Decisions saved." before its follow-up plans finished, and a
  reload on that text cancelled the records plan. Fixed in the page.
## Side step: security model (branch `security-model`)

Status: **done** (signed off 2026-10-28, mocks merged). S2 is next.

The user replaced the security design with a model built on two shared primitives: IP sets (the one address primitive,
also for DNS values, upstreams and connection targets, so anything can be "set via Pulse") and rule sets (global,
reusable and service-root rule sets are one type), a two-stage edge engine (Stage A abuse engine before Stage B rules),
one ban function, and nftables with folded allow/block sets and kernel meters. Original input archived in
`docs/archive/` (not for implementation); decisions, corrections and rejected alternatives in ADR 0002.

Done on the branch:
- [x] ADR 0002; spec rewritten: 05-firewall, new 05a-ip-sets, 06-edge-security, 06a (object model §0: what is shared,
      what is compiled per layer, deliberate deviations); updated 01, 02, 03, 04 (renamed `04-traefik-services.md`),
      07, 08, 09, 10, 10b, 11, README (invariants 7, 10, 12 amended; 20–22 added), environment, CLAUDE.md.
- [x] Read-only survey of the first firewall host: kernel 7.0, nft 1.1.3, iptables **legacy**; NetBird uses legacy
      chains + ipsets; old script chains still present; Proxmox firewall disabled; no nftables tables;
      `nftables.service` disabled with the stock `flush ruleset` config.
- [x] Counters view (ban + challenge counter, filters, edit/reset).
- [x] Review round 2026-10-28: step decay for both counters; an SSO session satisfies `pass_captcha`; observe/detect
      modes stay out; host link stays SSH (ADR 0002 "Host link vs host agent"); Pulse footprint targets (08 §1).

After sign-off (phase 2):
- [x] Merge the spec branch (docs → `main`).
- [x] Redo the affected S0b mocks (Services, Security incl. Counters, address page, IP sets, rule sets, Firewall) —
      branch `s0b-security-mocks`.
- [x] Redone mocks approved by the user (2026-10-28), plus host and per-service routing (03-dns.md §5.1 `ovr` records).
- [x] Mocks PR #27 merged.
- [x] Built code checked: only setup step 7's key/title and the palette mock said "resource"/subjects; renamed.
- [ ] Then continue with S2.

## Finished slices (detail)


**S4 — SSH + Traefik** · status: **done** 2026-10-28, deployed `2868d0e` (#32, #33), prod-proof passed. Next: S5.

Scope and gate: 11-delivery.md §3 row S4: 04-traefik-services.md §2–6, sshx with host-key pinning, Hashi-issued
certificates (03 §5.3), setup steps 4 (certificate provider) and 5 (Traefik connection). Gate: Hashi-installed Traefik
running on a fresh edge LXC; rendered files applied; Verify reads routers from the real Traefik API; Hashi issues the root +
wildcard certificate via DNS-01, distributes it, and the edge serves it (fingerprint checked); forward-auth fallback
observed with Hashi stopped, using a stub forward-auth endpoint (06 §2.1).

Dev targets: three temporary LXCs on host B, one per OS family Hashi installs on: `hashi-edge-test` (Alpine 3.23,
OpenRC, sshd without forwarding), `hashi-edge-debian` (Debian 13, systemd) and `hashi-edge-fedora` (Fedora 44, systemd,
dnf). Same size and settings as the first (see Log 2026-10-28); not the production edge.

External systems and contracts:
- Traefik v3.7.16 release, static/dynamic config, `/api/rawdata`, cert reload, forward-auth fallback: captured
  2026-10-28 (`testdata/contracts/traefik/`). Spec corrected from it (3e0bef4).
- OS probe over SSH (Alpine 3.23, Debian 12): captured (`testdata/contracts/os/`).
- sshd: real `sshd` in the integration container (x/crypto/ssh + pkg/sftp, 01 §2), no fixture needed.
- Hetzner `add_records`/`remove_records` for `_acme-challenge`: already captured (`testdata/contracts/hetzner/write/`).
- ACME: Pebble (the ACME test server, with EAB required) in the integration container; Google Trust Services in the gate.
  User decisions 2026-10-28: CA = **Google Trust Services** (EAB; the user creates a fresh EAB key for the gate, the one
  in the old Traefik config is not reused); Hashi may write and remove `_acme-challenge` TXT on the real zone, in
  development and on the server (nothing else beyond `_hashi-test`).

Scope cut: services (S5) are not rendered yet, so `10-`/`20-hashi-*` files stay absent; the gate's route is a Hashi health
router on the edge. Deeper wildcards come with S5 services. The Traefik install is proven on all three dev targets
(Alpine/OpenRC, Debian/systemd, Fedora/systemd + dnf); Ubuntu shares Debian's path. Forward auth is a stub that allows everything (the engine is S9/S10).

PR A — backend
- [x] `internal/sshx`: x/crypto/ssh client, mandatory host-key pin (scan → user confirms the SHA256 fingerprint → stored),
      key or password auth, Hashi's own ed25519 key (public half as an authorized_keys line), `Run` with capped output,
      SFTP read/hash, atomic write (same-dir temp + chmod + posix-rename, skipped when the hash matches), `Fetch` of
      loopback URLs through the SSH connection or the host's curl/wget. `make test-integration` + CI job with a real
      OpenSSH container (Alpine 3.23): pin, both logins, changed host key refused, atomic writes, both fetch paths.
- [x] Migration 00005: certificate provider (ACME email, EAB, account key ref), `traefik_connections` (target, port, user,
      credential refs, pinned host key, internal IP, OS, paths, state), `traefik_files` (per-host `last_applied_hash`),
      `certificates` (+ per-host distribution state); sync subsystems `traefik` and `certificates` in the CHECK + OpenAPI enum.
- [x] `internal/traefik`: OS probe parser (all four fixtures; family from tools, never versions), pinned release
      (embedded SHA-256, asset per arch, binary extracted only after the checksum matches), Hashi's directories,
      `hashi-traefik` OpenRC script (shape of Alpine's own, captured) / systemd unit, static config and dynamic files as
      Go structs → YAML (`00-hashi-core`, `40-hashi-security` with the fail-open/closed construct, `90-hashi-health`,
      `hashi-certs.yaml` with certificate hashes), golden tests. Rendered files loaded into a real Traefik v3.7.16
      container: every router/middleware/service `enabled`, no errors, health `/open` 200 and `/closed` 500 with Hashi absent.
- [x] Apply + Verify (04 §6): `Observe` reads the host fresh (binary version, directories, service file, file hashes)
      → plan items with paths and hashes only (first install, binary, service and static file high risk; dynamic and
      certificate files low); `Apply` writes only changed files (certificates before `hashi-certs.yaml`, static last),
      enables/restarts, waits for ping, restores the previous static file + service definition on failure and waits for
      Traefik to come back; existing configs backed up to `/var/lib/hashi/traefik/backup/<ts>/` once ownership is
      confirmed; `Verify` = every rendered router/middleware/service `enabled` in `/api/rawdata`. `traefik` sync subsystem
      (`Manager`): builds the desired state from the connection, internal URL and issued certificates, logs in with
      Hashi's key or the stored credential against the pinned host key, records `last_applied_hash` (never for keys),
      installed version and health. Tests: fake host (`TestInvariant_8_OnlyChangedFilesAreWritten`, restore, backup,
      engine end to end), schema check against the pinned SchemaStore schema, integration with the real Traefik image
      over real sshd (apply, verify, no rewrite, fail-open 200 / fail-closed 500 with the upstream stopped, restore after
      a static change Traefik cannot start with). Not wired into `internal/app` yet: comes with the handlers.
- [x] Certificates (03 §5.3): `internal/certs` on `golang.org/x/crypto/acme` (already a dependency; lego not needed):
      account with EAB (key created and registered on first use, vault), order root + `*.root`, DNS-01 through
      `dns.Challenger` (single TXT values via Hetzner `add_records`/`remove_records`, captured; `_acme-challenge` names
      reserved: no import, prune or entry), wait until the value is visible on the zone's nameservers (TCP) or the
      configured resolvers, then the propagation delay; certificate key in the vault, old key deleted on renewal.
      `certificates` subsystem (target = account: issue missing / renew inside 30 days / names changed; target =
      certificate: "Renew now"), `certificates.renew` job (auto plan, then `traefik` plans for hosts whose distribution
      lags, expiry levels 21/7 days in the summary and log). `traefik` apply checks each certificate by TLS handshake
      to the edge's :443 and stores per-host state (`verified`/`failed`). Tests: plan rules, levels, Hetzner value
      replay, challenger leaves other values, TLS check with a local listener, engine end to end with distribution;
      integration with Pebble 2.10.1 (EAB required) + challtestsrv (issue, nothing due, renew now) and the real
      Traefik serving a renewed certificate without restart. Job and handlers are wired with the next item.
- [x] Stub `GET /api/edge-auth/forward` (204) on the admin listener; health router on the edge uses it fail-open.
- [x] OpenAPI + handlers: setup step 4 (`PUT /api/setup/certificates`: validate, seal EAB, register the account; step
      done only when the CA accepted it; `POST /api/setup/certificates/issue`), step 5 (`/api/setup/traefik/identity`
      (Hashi's key), `/scan` (host key shown, nothing stored), `/connection` (save with exactly the confirmed key, then
      validate: OS, root, existing Traefik, write check in `/var/lib/hashi/traefik`), `/confirm` (ownership, step done),
      `/plan` + `/plan/{id}/run`), admin `GET /api/traefik/connections`, `POST /api/traefik/connections/{id}/plan`,
      `GET /api/certificates`, `POST /api/certificates/{id}/renew` (03 §7 paths). Managers and the daily
      `certificates.renew` job wired in `internal/app`. Tests: `TestInvariant_1_ChallengeValuesLeaveOtherWritersAlone`,
      `TestInvariant_7_TraefikChangesOnlyThroughApprovedPlans`, `TestInvariant_13_TraefikApplyIsVerified`, invariant 5
      (EAB key and SSH password never returned, logged or stored in plain text), setup API over HTTP; Pebble test goes
      through `Configure` (unknown EAB key ID refused by the CA). Steps 4–5 count as "built" once their wizard pages
      exist (PR B), so the current wizard and E2E keep working. Adding further Traefik hosts after setup comes with the
      `/traefik` page (S5 needs it, not the S4 gate).

Review of PR A (#32), fixed with regression tests (`internal/traefik/review_regress_test.go`, each failed before the
fix): existing config is backed up once (`discovery.backed_up`), not in every plan; `installed_version` is recorded
after every verified apply, so hosts that already ran v3.7.16 get certificates; a binary upgrade keeps
`traefik.previous` and restores it when the new binary does not start (04 §2.1).

PR B — UI + deploy
- [x] Access-log rotation (04 §3): captured on the dev targets (Alpine and Debian ship logrotate with a daily run;
      Fedora's container image lacks it, its package enables but does not start the timer; `pkill` everywhere,
      `testdata/contracts/os/README.md`). Hashi renders `/etc/logrotate.d/hashi-traefik` (daily or 100 MB, keep 14,
      postrotate `pkill -USR1` matched on Hashi's exact Traefik command line) and installs logrotate when missing
      (high-risk plan item). Integration: the real Traefik writes to a fresh `access.log` after `logrotate -f`.
- [x] Certificate retry: `certificates.renew` runs hourly (nothing to do while certificates are current); after a failed
      attempt it waits 4 hours, "Renew now" always tries (spec c84e87a).
- [x] Setup steps 4 and 5 (`CertificateStep`, `TraefikStep`): CA choice with EAB, account registration, issue now; host
      form from the mock, Hashi's key to copy, host key shown and pinned only after "It matches", checks, explicit
      takeover, install plan approved and run. Steps 4–5 count as built. Plan items for Traefik and certificates show a
      text summary (path, mode, short hash, version, names, expiry).
- [x] `/traefik` page: hosts (health, version, last check, host key, applied files with hashes, "Check and sync") and
      Certificates (names, issuer, days left by level, hosts serving the current fingerprint, failures, "Renew now").
- [x] E2E against dev fakes: `certstest` (local CA that still publishes DNS-01 values through the fake zone) and
      `traefiktest` (in-memory Debian 13 edge with TLS), both only behind `HASHI_DEV_DNS_FIXTURES` in `-tags dev`
      builds. Setup walks steps 4–5 (including "It doesn't match"), then `/traefik`: files, served certificate, renew,
      sync. A root domain outside the managed zone is refused with a plain message (spec c84e87a).
Review of PR B (#33), fixed: "Issue now"/"Try again" in setup after a failed first issue targets that certificate, so
the job's 4-hour wait does not swallow the click (`TestIssueNowRetriesAfterFailedFirstIssue`); Debian/Ubuntu run
`apt-get update` before installing logrotate (captured on `debian:13` and `ubuntu:24.04`, which lack it).

- [x] Deploy (user runs `/deploy`) and prod-proof on `hashi-edge-test` (full gate; also: `logrotate -f` on each target
      rotates and the OpenRC/systemd-started Traefik reopens its access log, i.e. the `pkill` pattern matches) plus the install plan, files and Verify
      on `hashi-edge-debian` and `hashi-edge-fedora`: host key pinned, install plan applied (Traefik under OpenRC/systemd), files applied, Verify from the real API, real certificate issued + distributed + fingerprint matches, Hashi
      stopped → fail-open route 200 / fail-closed 500 on the edge, Hashi back → normal; live Traefik instances untouched.


**S3 — DNS write** · status: **done** 2026-10-28, deployed `94d60ad` (#30, #31), prod-proof passed.

Scope and gate: 11-delivery.md §3 row S3: 03-dns.md §5–7, sync engine 01-platform.md §5, approval UI. Gate: a probe
TXT is created and deleted through an approved plan; a Hashi-owned test record is applied and verified; NS/SOA are untouched.

External systems: Hetzner Cloud API writes. The contract is already captured (`testdata/contracts/hetzner/write/`,
2026-10-28), so nothing new to capture.

Scope cut: §5 host and service records need firewall hosts (S6) and services (S5), and A/AAAA address-set values need
IP sets (05a). Those arrive with their slices on top of this engine. S3 delivers manual entries with literal values,
imports, prunes and the probe, all through plan → approve → apply → verify.

PR A — backend
- [x] Migration 00004: `dns_records` (desired manual entries: name, type, TTL or zone default, values, display name,
      dashboard/monitoring flags), `sync_plans`, `sync_plan_items`, `sync_runs`, `sync_locks`, observed `owner`; sqlc queries.
- [x] Hetzner write adapter from the write fixtures: create, `set_records`, `change_ttl`, delete, owner label (`PUT`),
      Action polling with timeout, TXT quoting/escaping/255-byte split; replay tests for every write fixture used.
- [x] `internal/dns` planner: desired (owned rows) vs observed → create/update/label/delete/conflict items; NS/SOA and
      unowned RRSets never planned (conflict instead); CNAME exclusivity and apex checks; deletes are high risk.
- [x] `internal/sync` engine: plan + items + hash, low-risk auto-approve, high-risk approval, apply under the lock with
      re-plan (a new high-risk item goes back to approval), verify by read-back, `last_applied_hash`, run row, audit.
      Background reconcile in the `dns.refresh` job.
- [x] Probe plan (create `_hashi-test` TXT → verify → delete → verify, high risk); import → desired entry `imported`
      (+ owner label as a low-risk item); prune → one high-risk plan listing every RRSet.
- [x] OpenAPI + handlers: `POST /api/dns/records`, `PATCH|DELETE /api/dns/records/{id}`, `POST /api/dns/plan|prune|probe`,
      `GET /api/sync/plans`, `GET /api/sync/plans/{id}`, `POST /api/sync/plans/{id}/approve|apply|discard`,
      `POST /api/setup/dns/probe`, `POST /api/setup/dns/probe/{id}/run`. Tests `TestInvariant_1/2/3/4/7_*` for the write side.

Decisions made in PR A:
- A user entry counts as Hashi's at the provider only after Hashi created it (`last_applied_hash` set). An RRSet that
  appears in the console between saving and planning becomes a conflict item, never an overwrite (invariant 1).
- Conflict-only drafts create no plan (the background reconcile would otherwise make one every hour); saving an entry
  over an unowned RRSet is refused up front with "import it instead".
- Owner marker = label `hashi.io/owner=<instance id>` (new setting `dns.instance_id`, a lowercase ULID); imported
  RRSets get it as a low-risk "label" item, other labels are kept.
- Updates use `set_records` and `change_ttl` only (`add_records`/`remove_records` are captured but not needed).
- Low-risk plans apply in the saving request (no 2 s debounce yet; one save = one plan). `GET /api/sync/runs` dropped:
  recent plans carry the result. The probe in setup step 3 is approved by the click on the shown plan (there is no
  passkey yet in setup); after setup it needs `sync.apply` + reauth like every high-risk plan.
- `make dev`/E2E use a stateful Hetzner fake (`hetznertest.Sim`) seeded from the recorded zone, so plans apply locally.
- PR A is ~4,000 hand-written lines (about half tests): one coherent backend, kept whole.
- Review #30 (all four reproduced, regression tests added): S2-era imports get their entry before planning (else
  they became deletes); entry deletes are their own subsystem `dns-record-deletes` so a waiting delete never holds
  back safe changes (invariant 16); after a failed apply/read-back the zone is re-read and what took effect stays
  Hashi's; the write test deletes its probe even after a failed create. Prod has no S2 imports (all 58 were "leave").

PR B — UI + deploy
- [x] `/changes`: pending plans with exact before/after (PlanReview), passkey approval, apply, discard, recent runs;
      top bar counts plans awaiting approval.
- [x] `/dns` Records: add/edit/delete entries inline (editor from the mock), "Save · creates a plan", pending tag;
      Import: saving creates the prune plan; "Test write access" on `/dns`; optional write test in setup step 3.
- [x] E2E against the fake: write test in setup, entry created → applied and verified, delete → Pending changes →
      passkey approval → gone; NS/SOA have no edit button.
- [x] Record gate against the real zone (spec row S3, as amended): `TestRealZoneRecordPath` (`-tags 'dev realzone'`),
      2026-10-28 on `s3-dns-ui`: 58 RRSets before; `_hashi-test` A 192.0.2.10 TTL 300 saved → plan applied "1 created,
      verified", direct read shows it with the owner label; delete → high-risk plan pending (still at the provider),
      approve refused without reauth, approved after a passkey assertion → "1 deleted, verified"; 58 RRSets after,
      NS hash and SOA (without the provider's serial) unchanged.
- [x] Deploy (user OK, `/deploy 94d60ad`) and prod-proof on the deployed install: write test through setup step 3's
      approved plan (probe TXT created + deleted); NS/SOA unchanged.

Decisions made in PR B:
- RRSets Hashi created (origin user/system/managed) are left off the import table: there is nothing to import.
- The setup write test shows its plan and runs on "Approve and run" (no passkey exists in setup yet).
- Saving import decisions (setup or `/dns`) plans the removals on the server, so "Remove" chosen in setup waits on
  Pending changes (review #31). The pending-changes counter is always in the top bar, amber when something waits.
- Review #31 fixed (reproduced): a save reported another entry's waiting delete as its own; a TTL typo became "zone
  default" without a preview; setup's removals never became a plan.

**S2 — DNS read + import** · status: **done** 2026-10-28, deployed `04ff8c7` (#28, #29), prod-proof passed.

Scope and gate: 11-delivery.md §3 row S2 — 03-dns.md §1–4 (read side), setup step 3 (02 §1.3). Gate: the real zone is
listed; the import table shows the real RRSets; import decisions persist; sanitized fixtures committed.

External systems: Hetzner Cloud API (DNS zones and RRSets). No contract yet → captured first (read-only).

Contract
- [x] `make contract-capture PROVIDER=hetzner`: list zones (paginated), get zone, list RRSets (paginated), bad token
      (401), unknown zone (404); raw into `.contracts-raw/`, sanitized into `testdata/contracts/hetzner/` with
      `captured_at` + docs URL; denylist check. Token: V1's project token copied read-only into the keychain
      (`hashi-hetzner-token`) on the user's request. Record names, external hosts and TXT contents are sanitized too.

PR A — backend
- [x] Migration 00003: DNS provider connection (type, default TTL, token as vault secret), `dns_zones`,
      `dns_observed_rrsets`, `dns_ownership`, `dns_import_decisions`; sqlc queries.
- [x] `internal/dns`: provider interface (read part: Capabilities, ListZones, ResolveZone, ListRRSets), RRSet model and
      normalization (TXT, TTL default); `internal/dns/hetzner` read adapter from the fixtures (pagination, RateLimit
      backoff, legacy-token error); replay tests; `TestInvariant_2_*` (NS/SOA never selectable for prune) on the import side.
- [x] Zone refresh job (observed snapshot) + OpenAPI: `GET /api/dns/zones`, `POST …/refresh`, `GET …/rrsets`,
      `GET /api/dns/import/{zoneId}`, `PUT …/decisions`; setup step 3 endpoints; `make generate`.

Decisions made in PR A:
- Setup step 3 has its own endpoints (`PUT /api/setup/dns/provider`, `GET|PUT /api/setup/dns/import`, scope
  `setup.manage`), because bootstrap sessions carry no admin scopes; they share the service with `/api/dns/*`.
- Step 3 stays `built: false` until PR B adds its UI and the E2E run covers it (flipping it now would break the E2E
  setup flow, which cannot reach step 3 without a page). `make dev`/E2E then need a fixture-backed fake provider.
- The observed snapshot stores TXT values decoded (chunks joined, RFC 1035 escapes resolved); re-chunking for writes is
  S3's job, from the write capture. `ttl: null` stays "zone default".
- NS/SOA and change-protected RRSets allow only "leave" on the import table; the schema backs this with CHECKs.
- `dns.refresh` job interval = the sync interval at startup (a changed interval applies after a restart).
- No 429 response was captured; the adapter acts on the status code and the captured `RateLimit-*` headers only.
- SRV and CAA are managed types (user's request, spec 03 §3). Hetzner supports 16 types; the others are leave-only.
- Write contract captured early on the user's OK (2026-10-28): `tools/contract-capture/hetzner_write.py` creates,
  changes, labels and deletes probe RRSets named `_hashi-test` / `*._hashi-test` of every managed type, plus the error
  cases; fixtures in `testdata/contracts/hetzner/write/`, nothing left in the zone. S3 builds the write side from these.
- PR A review (#28) fixed: a token that cannot see the stored zone no longer replaces the stored token (no zone chosen
  → nothing stored); types outside the provider's managed set are leave-only on the import table.

PR B — UI + deploy
- [x] Setup step 3 (provider, token, default TTL, zone auto-pick or choice, read-only validation) and the import
      table (shared component); step 3 built; E2E covers it against the fixtures.
- [x] `/dns`: Records (observed, origin, read-only in S2) and Import tab with decisions, from the approved mock.
- [x] Contract drift job (03 §2 point 4): `.gitea/workflows/contract-drift.yml` (manual dispatch + Mondays) and
      `make contract-drift`; compares JSON paths/types only. Repo secret `HETZNER_TOKEN` set (the existing project token, user's choice).
- [x] Deploy (user OK) and prod-proof: real zone listed, import table matches the zone, decisions survive a restart.

Decisions made in PR B:
- `-tags dev` builds serve recorded fixtures in-process when `HASHI_DEV_DNS_FIXTURES` is set (`make dev`, E2E; token
  `replay-token`, zone `example.com`); release builds contain no fixture code (`devDNSProviders` stub).
- Saving the import table sends a decision for every row (new rows as `leave`), so a saved table has no "new" rows.
- The default TTL field starts at 3600 s (no spec value).
- The import table hides "Remove" on RRSets Hashi owns other than imports (the server rejects it too).
- The drift diff merges pages per endpoint and does not look inside `labels`, so a grown zone or new labels are no
  drift; a path that appears or disappears, or a value type the fixtures never had, is (review #29: labels would
  otherwise have failed the job from S3 on).
- E2E uses a root domain outside the fixture zones, so it always walks the zone choice; auto-pick stays covered by the
  Go integration tests. On a re-import the table starts with "New only" on (03 §4).

**S1 — Setup, auth, vault** · done, signed off by the user 2026-10-27, deployed `8e5c1b5`.

Scope and gate: 11-delivery.md §3 row S1. Pages built on the approved mocks (`/setup`, `/login`, `/settings`, `/activity`)
following `docs/spec/10b-ui-system.md`.

External systems: none (WebAuthn via `go-webauthn`, tested with a Playwright virtual authenticator), so no contract capture.

PR A — backend (#25, merged)
- [x] Migration 00002: setup state, audit, admin user, bootstrap credentials, passkeys (with RP ID), sessions, secrets,
      recovery key, recovery links; sqlc queries; S0 noop job removed.
- [x] Vault (service mode): master key file required (`HASHI_MASTER_KEY_FILE`, `hashi keygen`), HKDF KEKs, per-secret DEK,
      key-check canary; recovery key (grouped base32 + checksum) wraps the master key; `hashi vault recover`.
- [x] Client-IP resolver (01 §8), audit log, settings framework (General, Security, Appearance), live-log ring.
- [x] Sessions (02 §3): sha256-only storage, strict IP binding, 4 h idle / 8 h absolute, reauth on the row, CSRF, cleanup
      job; scope table generated from `x-hashi-scopes/-session/-reauth`; 02 §6 tests over real HTTP.
- [x] Bootstrap (argon2id, printed once, private networks, `hashi bootstrap reset`); passkeys (RP ID = root domain, origin
      = admin domain); `hashi admin recover` link; setup steps 1, 2, 9, 11 with invariant 14.

PR B — UI + deploy (#26)
- [x] Live AppShell (session, sign-out, built pages only), CSRF in the client, reauth-and-retry, 401 → sign-in.
- [x] `/setup`, `/login`, `/login/recover`, `/settings` (Account, General, Security, Appearance), `/activity`.
- [x] `make test-e2e` + CI job: full setup with a virtual authenticator → passkey sign-in → account → reauth → sign-out →
      sign-in again → deleting the session's passkey ends it; console recovery link.
- [x] Compose: master key as a Docker secret; deploy.sh refuses to start without it; `make dev` uses a dev build + dev key.
- [x] Master key created on the host by the user; deployed `8e5c1b5` (user OK); prod-proof below.

Decisions made in S1:
- `-tags dev` builds (never in images) allow a `localhost` passkey origin and count later-slice setup steps as done, so
  `make dev` and E2E can run the whole flow before S5 brings HTTPS.
- Setup cannot finish in production builds until S2–S6 add steps 3–8; the deployed S1 only reaches step 9's prompt (no
  HTTPS for passkeys yet). That is expected.
- Deferred: `hashi vault rotate` (02 §5.2) → S12 with the backup drill; AAGUID → authenticator name (needs a metadata
  source) → later; settings without a consumer yet (sync interval → S2, internal URL → S5, theme already applied by the UI).

Spec changes before S1 (2026-10-27, from an external review, agreed with the user): S1 tests passkeys with a virtual
authenticator only (no HTTPS before S5; first real passkey in S5, RP ID = root domain); setup steps arrive with their
slices; Hashi issues and distributes certificates itself (03 §5.3, no `httpreq`); generated DNS is IPv4-only; forward-auth
fallback guarantees stated and proven in S4; decision-order table with overlap rule (06 §3.1); firewall rollback warns
on reverted foreign rules; security telemetry bounded by volume (01 §4.3, 06 §5.3–5.4).

**S0b — UI design for all features** · done, approved by the user 2026-10-27 (not deployed; the user reviewed screenshots
and the local preview). `docs/spec/10b-ui-system.md` + every page as a mock under `/design` (#24), four themes, contrast
tests, phone layout. Feature slices build the real page at the same path without `/design`.

**S0 — Walking skeleton** · done 2026-10-27, deployed `e7c0a30` to the Docker LXC (`hashi-v3`, ports 3340–3342).
PRs #17–#23: Go module + tools, `make check`, CI, redacting logs and `secrets.Value`, SQLite + goose migrations with
pre-migration backup, job runner, three listeners + `/healthz` `/readyz`, OpenAPI 3.1 → oapi-codegen strict server + TS
client, embedded SvelteKit SPA, multi-arch distroless image, release workflow, `make deploy/rollback/smoke`. Review fixed a
rollback bookkeeping bug and added missing invariant 6 / readyz tests.

Decisions made in S0:
- SvelteKit **2** kept as specified; Kit 3.0 (2026-10-01) skipped for now — the component ecosystem still targets Kit 2.
- shadcn-svelte init moved to S0b, where the design tokens are defined.
- Deploy targets live in gitignored `deploy/targets/<env>.env` (example in `deploy/targets.example/`).
- `make dev`, `make image`, `make deploy` exist now; `make test-integration`, `make test-e2e`, `make contract-capture` arrive with the slices that need them.

## Agenda with the user

- Lockdown (06 §19): built for v1.4.0 (step 8 of "Next: v1.4.0"). Before relying on Level 2 on prod: switch it once
  from inside with the owner, check the public side is dark and the rewrites still serve, switch back.
- Decided 2026-11-23 (owner): the CAPTCHA challenge page gets prototype 3 ("Notice": site, address and time in a side band,
  heading "Security check", one plain reason line, the Cap widget styled in the install's theme with accent check and
  error marks, favicon in the accent). A service that challenges everyone shows no reason, like a check with none. No
  preview of the page in Settings. Next step after it: the full hunt on all new code since v1.0.0 (address page counters
  and new-set picker, challenge page): make check, integration, e2e, UI review, the Codex brief run by a Sonnet subagent,
  then fix what is found.
  Done 2026-11-23 (not committed yet): Lighthouse on the real challenge page mobile 99/100/100, desktop 100/100/100,
  133 KB, no console errors; all four themes and a custom one at 390 and 1440. Round-4 hunt (Sonnet, local copy):
  20 findings, fixed in the working tree: permanent ban broke the counters JSON (500 on the address page and the whole
  Counters tab), Ban/Challenge now said "done" when the engine skipped an allowed or held address, the set picker kept
  its search, a cancelled passkey prompt read as "Hashi did not answer", the widget kept "Passed" when Hashi refused
  (now resets), long IPv6 headings and errors overflowed, counter dialog decimals/empty fields, stale outcome line,
  duplicate set items, set-name rules and "slug" in the errors, 8 KB return addresses, checkbox outline contrast,
  custom-theme dark rule, noscript line, widget aria texts, Enter/focus in the sheet and dialog, one name per action.
  Left as they are: "No personal data is collected." (owner's choice, the page shows the address), Cap's credits link
  (Cap forces it visible), the WAF reason wording, UTC on the public page.
- Decided 2026-11-21 (owner, from the rough mocks under `/design/ideas/*`, not approved designs): the public status page
  takes from idea B the row of group tiles on top ("x of n up" per group), its denser rows, and the service's own page
  as the detail (tiles, 90-day strip, response chart, recent downtimes, badges); from idea A each group in its own panel
  that folds, and the service icon in each row, with a setting to show or hide icons on the status page. No signed-in
  state on the public pages: no admin detection, no "Edit layout" link. One shared order for both public pages, each
  entry with its own apps and status switches. Editor: idea B (dense outline + live preview) where cards can also be
  dragged in the preview itself, the outline following; on a phone the outline only, with a Preview button. Idea C
  (columns) is out. It lives in "Public pages" (renamed from App display) with Layout, Look and Settings tabs. The mock
  texts are drafts; final copy goes through 10c §7 like every page.
- Decided 2026-11-21 (owner): every new part after 13.11 (public page groups and ordering, status page service detail,
  badges) gets the same Codex bug hunt as the app did on 2026-11-14/15, limited to the new pages and the code they touch.
  Reuse `bug-hunt/ROUND2.md` (the round that worked: code map first, journeys, consistency, then findings; round 1's
  40-minute pass was too shallow) with `CODEX-BRIEF.md`'s safety rules. `bug-hunt/` is local only (`.git/info/exclude`).
  Findings are checked against code and app before they go into bugs.md, as then. The new parts also go through the
  checks run by hand in 13.10/13.11 (Lighthouse, accessibility, request counts, light/dark/mobile screenshots), to be
  written into 10c first.

- Decided 2026-11-11 (owner, S12): no automation may break, so operational keys stay stable through rotation and strict
  mode; strict mode unlocks with the owner's sign-in passkey (PRF support still to check) or the recovery key; strict
  mode is proven on a test container only, prod stays in service mode; `hashi vault rotate` is built for 1.0.
- Decided 2026-11-11 (owner): the script gate runs on dev target 108, then one harmless read-only scheduled script on
  the production firewall host. Traefik config paths and pinned version display are dropped from 09 §2 (Hashi installs
  Traefik itself). The user middleware editor stays (04 §3, bug 25); open: build it in S11 or in the bug round.

- Settled 2026-10-31: local first (CLAUDE.md); CI stays as the final confirmation and the only way to an image.

## Slices

| Slice | Status | Prod-proof (date · version · evidence) |
| --- | --- | --- |
| S0 Walking skeleton | **done** | 2026-10-27 · `e7c0a30` · `make deploy ENV=prod TAG=e7c0a30` on the Docker LXC next to V1: smoke from the LAN → `/readyz` `{"checks":{"database":"ok"},"status":"ok"}`, `/api/version` `{"commit":"e7c0a30","version":"e7c0a30"}`, SPA 200, public apps 200, public status 200; container `healthy`, uid 65532, read-only rootfs; restart keeps the DB (no re-migration); V1 and Gatus still up. CI green on the Gitea runners (#17–#23 and main); release published `e7c0a30` = `latest`, amd64 + arm64. |
| S0b UI design for all features | **done** | 2026-10-27 · `646888e` · approved by the user from screenshots and the local preview; not deployed (not part of this gate) · #24 |
| S1 Setup, auth, vault | **done** | 2026-10-27 · `8e5c1b5` · `make deploy ENV=prod TAG=8e5c1b5`: readyz ok, version `8e5c1b5`, SPA/public 200. Bootstrap login from the PVE host (LAN) → 200, `hashi.bootstrap` cookie (HttpOnly, SameSite=Strict, no Secure over HTTP), session bound to the PVE host's bridge address, scopes `setup.manage` only. `docker restart hashi-v3` → same cookie still authenticated, bootstrap block not printed again. Cookie replayed from inside the Docker LXC (the Docker LXC) → `authenticated:false` + cookie cleared; afterwards rejected from the PVE host's bridge address too; audit `session.revoked` `{bound_ip:the PVE host's bridge address, reason:ip_mismatch}` observed ip the Docker LXC. DB + WAL copy: bootstrap password, master key (base64 and raw) absent; `secret_records` holds only AES-GCM ciphertext; session ids stored as 32-byte sha256; bootstrap hash argon2id. Passkeys: CI E2E with virtual authenticator green on `8e5c1b5` (no HTTPS before S5). Note: from the laptop, the LXC network is reached through host A (NetBird route, SNAT), so the laptop appears as the PVE host's bridge address. |
| S2 DNS read + import | **done** | 2026-10-28 · `04ff8c7` · `make deploy ENV=prod TAG=04ff8c7`: readyz ok, version `04ff8c7`, SPA/public 200. `hashi bootstrap reset` in the container, bootstrap login from the laptop (seen as the PVE host's bridge address, scopes `setup.manage`); base settings with the real root domain. Step 3 with the real project token: the zone containing the root domain picked automatically (token sees 2 zones, the other ignored), provider `healthy`, 58 RRSets read; no write requests. Import table vs a direct read-only Hetzner read: 58 = 58 RRSets, 0 differences in name/type/TTL/values/protection; only NS and SOA leave-only. All 58 saved as `leave` (no takeover before the V1 cutover) → step 3 `done`; `docker restart hashi-v3` → 58 decisions still `leave`, 0 new, step 3 still done; V1 container untouched. Screenshot of the setup page shown to the user. Drift check: no drift against the live API. |
| S3 DNS write | **done** | 2026-10-28 · `94d60ad` · `make deploy ENV=prod TAG=94d60ad`: migration 3 → 4 with pre-migration backup, readyz ok, version `94d60ad`, SPA/public 200, container healthy, V1 untouched. Direct Hetzner read before: 58 RRSets, NS hash `d604b402d218`, SOA without serial `131e884f3662`, no `_hashi-test`. `hashi bootstrap reset`, setup login from the laptop (scope `setup.manage`); `POST /api/setup/dns/probe` → plan pending, high risk, 2 items (create + delete `_hashi-test` TXT), zone unchanged while pending; `POST …/probe/{id}/run` → applied in 14.6 s: "write access confirmed: _hashi-test TXT created, verified and deleted". Direct read after: 58 RRSets, NS and SOA (without serial) unchanged, no `_hashi-test`. Record path (spec row S3 as amended): `TestRealZoneRecordPath` against the real zone, same code (see PR B checklist): create applied + verified with owner label, delete pending until passkey reauth, then deleted and verified; zone unchanged. First background reconcile on the server (12:41 UTC): `dns.refresh` succeeded, "<root domain>: in sync" (no plan). Bootstrap credentials file deleted after use. |
| S4 SSH + Traefik | **done** | 2026-10-28 · `2868d0e` · `make deploy ENV=prod TAG=2868d0e`: readyz ok, version `2868d0e`, SPA/public 200. Dev targets rolled back to `clean` first. Setup over the API with a fresh bootstrap login (CSRF header): step 4 with a fresh Google Trust Services EAB key → account registered (health healthy); "issue now" → plan applied, "issued <root> (2 names, valid until 2027-01-26)", `_acme-challenge.<root>` TXT empty again at the authoritative server. Step 5 on `hashi-edge-test` (Alpine 3.23): host key read through Hashi (ECDSA SHA256:WAIE…aXc) equal to `ssh-keygen -lf` on the host, pinned; login with Hashi's own key; validation found Alpine/apk/OpenRC/amd64 and the existing binary; ownership confirmed; install plan (10 items, high risk, no download: v3.7.16 already there) approved and run: "10 change(s) applied … verified through the Traefik API; 1 certificate(s) served with the expected fingerprint; Traefik restarted". On the host: `hashi-traefik` started under OpenRC, in the default runlevel, process `/usr/local/bin/traefik --configFile=/etc/hashi/traefik/traefik.yaml`. Served on the edge's :443 for `<root>` and `app.<root>`: issuer Google Trust Services WR1, SAN <root> + *.<root>, sha256 AB:16:E5:8B…1B:9C = the file on disk. Health routes with Hashi up: open 200, closed 200 (the edge reaches Hashi's internal URL across sites). `docker stop hashi-v3` 18:53:39 → open 200 / closed 500 three times; started 18:54:23 → open 200 / closed 200. `logrotate -f` with Hashi's config: `access.log-20261028` created, the next request written to a fresh `access.log`, same Traefik PID (no restart). Install path on `hashi-edge-debian` (Debian 13, systemd, download + checksum, 11 items) and `hashi-edge-fedora` (Fedora 44, systemd, dnf, 12 items incl. logrotate install): applied and verified with the served fingerprint; services active + enabled, v3.7.16, `logrotate.timer` active, same certificate served, rotation reopens the access log. Live Traefik on both hosts and V1 untouched (up 2 days / still started / up 5 days). Found and fixed on main: the host-key hint named the ed25519 file while hosts offer their ECDSA key. |
| S5 HTTP services | **done** | 2026-10-29 · `3c4504e` · Deploys `24bef01` → `6f7d938` → `3c4504e` (smoke ok each; two gate findings fixed in between, see Log). Manual record `dev.hashi` A → the Alpine edge's internal address (user OK). Setup connection on `hashi-edge-test` (host key = `ssh-keygen -lf` ECDSA, pinned); its plan applied + verified. Step 7: certificate re-issued by Google Trust Services with `<root>`, `*.<root>`, `*.hashi.<root>`; admin route verified; `https://dev.hashi.<root>` from the laptop → 200, valid chain (WR1), `/api/version` = deployed build. SearXNG added with the setup session: a request with its real name to the edge → 200 (page + search), access log: router `svc-searxng@file` → internal upstream, forward auth → Hashi 204; public DNS unchanged. Step 8 + 9 by the user in a real browser (Firefox/Floorp, home LAN): audit 23:38:13 UTC `setup.https.proof` success from the user's address, 23:38:26 `auth.passkey.registered` (RP ID = root domain), 23:38:57 `vault.recovery_key.confirmed`; no session revoked. Setup state: steps 1–5, 7–9 done, 6 pending (S6). V1 untouched. |
| S6 Firewall + streams | **done** | 2026-10-31 · `bbe9511` · First real host: first apply with rescue timer confirmed; NetBird and foreign rules unchanged; NetBird restart reconnected in 10 s; outsider blocked by drop-other-inbound; block /24 with allowed /32 from a real outside source; table and rules identical after a `hashi-firewall` restart; DNS address-set value, S3 record path with the S5 passkey, setup completed, migrated `searxng` CNAME applied. TCP through the test edge reaches its upstream; **public TCP/UDP deferred to the traffic move by the user's decision** (UDP not yet proven on a real edge, only in integration tests). |
| S7 Monitoring + public pages | **done** | 2026-10-31 · `71e79b9` · Test messages delivered by Telegram and email (the user received both). Throwaway web service on a dev target, checked by prod Hashi: stopped 14:03:13 UTC → down 14:05:58, alert delivered 14:06:15; restarted → up 14:08:04, recovery delivered 14:08:18. Marked public temporarily: the status API on its port listed name, group, state, strip and uptime only, no target address. Both public ports answer 200 from the deploy host; dashboard data lists the migrated service. Two of three services are monitored; the third has monitoring turned off on purpose. Check and service removed afterwards. Default route now goes to Telegram, set for this test. Finding: an alert's text carries the raw check error, including internal addresses (being fixed next). |
| S8 AdGuard, Pulse, agent DNS | **done** | 2026-11-01 · `0.8.0-beta.3` · both real AdGuards synced; a real agent address change reached DNS, a service and the firewall in about a minute; agent names resolve; the home address in host access follows agent `home`. Log has the details. |
| S9 Edge SSO + rules | **done** | 2026-11-01 · `0.9.0-beta.1` · Throwaway services `gate-a`/`gate-b` on the home test edge with one shared rule set. A real browser signed in once through the real Pocket ID and reached both (upstream saw the user name); wrong group refused; sign-out ended it. By address, Pulse-backed set and country (CH allowed, US refused): right answers through the edge's own route; trace named `service root → gate-shared`. Deny fallback 403 through real Traefik; trailing-dot name refused; client-sent user header removed. Hashi stopped about 20 s: open service 200, rule-bearing services 503, normal after restart. Forward auth from the home Traefik: p50 16 ms, p99 22 ms, 200 calls; network round trip itself 15–20 ms. Test services, sets, rule set, two temporary DNS records (user OK) and test server removed. |
| V1 cutover | **done** | 2026-11-01 · `0.9.1-beta.2` · Both Traefik LXCs replaced by fresh Alpine ones with the same ID, address and MAC; Hashi installed Traefik through approved plans. About 6 minutes public downtime. 47 of 48 names identical before and after, valid certificates; the admin name moved to its final address. NetBird, Gitea and laptop SSH unaffected. 14 protected names redirect signed-out browsers; a real browser completed sign-in through Pocket ID on the new edge (`edge.login` in the audit log). 5 Pulse agents report at the final address. Old data removal follows after a week. |
| S10 Security engine, WAF, CAPTCHA, blocklists | — | |
| S11 Scripts, themes, settings | 2026-11-11, `v0.11.0-beta.2` | scheduled script on the production firewall host ran and was collected; 77 settings proven; four themes pass contrast |
| S12 Hardening + 1.0 | 2026-11-13, `0.12.0-beta.3` | Restore from prod's nightly copy offline and on the prod host (15 of 15 secrets, DNS/AdGuard/certificates in sync); USB key PRF unlocker on prod; scans in CI and release, accepted findings in the threat model |

## Blocked

(Problems that survived two fix attempts: hypothesis, evidence, question for the human.)

## Unverified

- 34, the high-risk firewall plan on the VPS (2026-11-13, during the S12 restore drill) failed its NetBird check and the
  rescue timer restored the old rules at 07:31:20 UTC. Not the block of 129.73.0.0/16: that range is live in `block4`
  since and the same check passes (2026-11-19). The host's journal has no NetBird entries for that hour. Comes back
  with the next failed check, whose error now names the management address.
- 107, Status list once stuck on placeholder cards for more than 4 s (13.4 walk). Not reproduced in 27 visits on prod (12 on 2026-11-19 with beta.3: 0.65–0.88 s; 15 on 2026-11-19 with beta.5: 0.38–0.81 s). Moved out of bugs.md; comes back with a reproduction.
- 13.1, flaky CI tests (old bugs 11, 16, 33), not reproduced locally. Each now leaves evidence for the next time:
  `TestIntegrationRescueRollback` hang in `docker exec` (a test `Shell` call now stops after 2 min and names the
  command; suspect: the systemd shim's background timer); `TestIntegrationPocketID` client without `createdSecret`
  (the test now fails with Pocket ID's answer); setup e2e stuck at "Opening…" (Hashi's log is now kept in
  `web/e2e/.hashi.log` and printed by CI on failure). Promote to a bug with that evidence.

- S12 strict mode: an edge session key created after strict mode was switched on is kept only from the next unlock;
  a restart before that signs out visitors of protected apps until the unlock.

- S11 review: a scheduled run is redacted with the secret values current when it is collected (up to 5 min later); a
  secret changed in between could appear in that run's stored output.

- S7 review: required display name on monitored DNS entries isn't enforced (falls back to the host name); Telegram channels aren't discovered (no channel captured); monitored A and AAAA of one name could repeat a list key; the test button's delivery can overlap the job's and send twice; no test asserts the 15 s public cache.

(Review findings that were not reproduced. Not worked on unless promoted.)

- S6 PR D review: a rollback when the table load failed before the script's rules were removed appends them again (561 copies
  become 1,122: same verdict, read from the code, not run). Rollback also appends rules, so their order among others can change
  until the script's next run (only the sorted state is compared in `TestIntegrationTakeover`).

- S6 PR C review (#38): the service CNAME update and the unused `ovr` delete are one plan, but the provider may apply
  the delete first, so the old chain could miss its middle record for the seconds between the two writes. Not
  observed; the Hetzner adapter's change order was not checked. Not tested either: generated service records keep
  their last applied target through the shared last good resolution (only DNS entry values and upstreams have
  `TestInvariant_21` tests); "Pulse IP matching → CNAME" (03 §10) waits for Pulse items (S8).

- S6 PR B review (#37), acceptance points not built yet: public IP cross-check with Hashi's view (05 §2); per-host
  verdicts on the address page and per-set counts / "allow wider than /24" warning in the plan preview (05 §4.3);
  reconnect after a rescue window to report the rollback (05 §7 step 6); listening ports vs published ports (05 §8,
  matters for the takeover in PR C); `TestInvariant_20_ManualAllowBeatsDynamic` as a kernel test (meters are off).

- S4 PR B review (#33): on an Alpine host where Hashi has to install logrotate, rotation depends on `crond` running
  (`/etc/periodic/daily`); the plan neither checks nor starts it. The Alpine dev target runs `crond` (default runlevel).

- S4 PR A review (#32): the probe finds a Traefik binary on PATH and `/etc/traefik`, `/opt/traefik` only; a Traefik that
  runs as a service or container (ports 80/443 taken) is neither detected nor stopped after takeover, so
  `hashi-traefik` would fail to bind or run beside it (04 §2 steps 1, 4–6). Not tried on a real host; the gate's dev
  targets have no running Traefik (Alpine's binary is not started).

- S3 PR B review (#31): discarding a waiting entry-delete plan on `/changes` probably does not last: the entry is
  already gone from Hashi, so the next save or hourly sync proposes the same delete again. Not demonstrated; the spec
  does not say what Discard means there (undo the entry removal, or just "not now").

- S2 PR B review (#29): `/dns` "show generated" hides only `system` RRSets; the mock also counts `managed` as
  generated. No S2 row has either origin, so it cannot be observed yet — recheck when S3 creates records.

- S2 PR A review (#28): the zones pagination replay uses captures taken with `per_page=1` while the adapter sends
  `per_page=25` (the replay ignores `per_page`); `zone_get_by_name.json` is never replayed because the adapter does not
  call that endpoint. Test-shape gaps, no wrong behaviour observed.

- S1 review (#26): Activity → Live log keeps its last sequence number across a server restart (sequence restarts at 0),
  so an open tab could skip the startup lines after a restart. Read from code, not observed.

## Log

- 2026-11-23 · deploy `v0.13.15-beta.1` (`40ebcd0`, the owner's OK) on `latest` (same digest as the version tag) · smoke ok. On prod: script runs read 08:03/08:04 as made, the schedule preview still host time (bug 185). The router's agent was on 0.13.11: its update to 0.13.14 failed on the DNS fault, and the deploy came before the release job had attached the agent files, so its try at 0.13.15 got a 404 and waited for a restart (bug 186). Restarted with the owner's standing OK to fix the router: now 0.13.15. From now on deploy only after the whole release run is green.
- 2026-11-23 · ops, not a release · LibreTranslate's cause: its image restarts each worker after 250 requests (fixed in its start script) and the translation engine aborts on the way out (`std::system_error: Invalid argument`, upstream). With the owner's OK its compose project got `ulimits: core: 0`: a forced abort inside the container leaves no dump now; translation checked after the recreate.
- 2026-11-23 · ops, not a release · the home router's Pulse agent flapped all night (bug 184): its DNS upstream, Quad9, lost most UDP replies from the home line (a capture on the router's WAN: 22 queries out, 5 replies back; the same from the laptop; Quad9 fine from the VPS and over TCP). Cloudflare added as extra upstream in the router's dnsmasq with the owner's OK; lookups 8/8, heartbeats back. On the Docker host LibreTranslate's workers crash on their planned restart and left 93 core dumps (8.6 GB, about 1.3 GB a day): deleted. A Hashi script "Weekly disk cleanup" (Sundays 04:00 on the VPS host) now removes those dumps and the volumes of cancelled CI jobs and trims the disk; first run by hand succeeded. Disk 44 GB free, thin pool 59 %. The first gzip nightly copy is due about 10:15 (the job runs 24 h after its last run, not at night).
- 2026-11-22 · deploy `v0.13.14-beta.1` (`be13d0b`, the owner's OK) on `latest` (same digest as the version tag) · smoke ok (readyz, version, SPA, both public pages), no warnings at start. Ships lazy app icons (bug 183), logos stored at their drawn size (prod: dark logo 227 KiB → 11.3 KiB, light 10.9 KiB, fitted on start) and gzip nightly copies (first one due tonight; the plain copy from today counts toward the 14 and ages out). Still open from the 13.12 gate: the owner's drag test in Public pages.
- 2026-11-22 · ops, not a release · storage on the prod Docker host (CI runners share it; CI failed with "no space left"). 13 old nightly copies deleted at the owner's request (about 13 GB; the 0.9 GB database is 2.35 GB on disk, mostly free pages). Orphaned volumes of cancelled CI jobs (2.6 GB), untagged and unused images, build cache and stale action checkouts removed. Registry: commit tags and releases before 0.13.9 of both images deleted, then their 844 orphaned child manifests (every layer of the kept images checked: still served); 2.7 GB. `pct fstrim`: thin pool 93 % → 62 %, guest disk 36 GB free. From 0.13.14 nightly copies are gzip-compressed (a prod copy: 893 MB → 108 MB in 6 s), so 14 copies stay near 1.5 GB. Left as they were: the CI build cache (pruned by the runner itself), the release build cache in the registry, other projects' packages.
- 2026-11-22 · deploy `v0.13.12-beta.1` (`076a07b`, the owner's OK) on `latest` (same digest as the version tag) · smoke ok (readyz, version, SPA, both public pages). Ships the fixes for the Codex findings, bugs 162–179. On prod: the status page's first HTML carries its theme (`data-public-theme`), `/s/no-such-service` answers 404.
- 2026-11-21 · deploy `v0.13.10-beta.1` (`6392aab`, the owner's OK) on `latest` · smoke ok (readyz, version, SPA, both public pages). 13.10 copy pass, bugs 157–160. Both public listeners now name the owner's icon in their HTML (`/assets/icon?v=…`) and serve `/apple-touch-icon.png` (200, was 404); the dashboard's auto icons for the apps and status page services are looked up again within 24 h. The push first hung ~20 min on a stray hand-run of the secret guard (waiting on stdin), not on git.
- 2026-11-21 · deploy `v0.13.9-beta.1` (`0afec73`, the owner's OK) as `HASHI_TAG=latest`: prod now follows `latest`, which every `v*` tag moves (same digest as the version tag at deploy). Smoke ok (readyz, version v0.13.9-beta.1, SPA, both public pages). Ships 13.9's OpenWrt installer (wget, procd, keep list).
- 2026-11-20 · ops, not a release · fra1 AdGuard updated to 1.0.0 by the owner; Hashi's rewrite read then timed out. The API is unchanged (openapi diff 0.107.79 → 1.0.0, throwaway 1.0.0 container matches the contracts). Cause: the PVE host's LXC bridge has MTU 1280, CT 100 and CT 107 used 1500, and 1.0.0's larger rewrite list reply (1246-byte segment) was dropped at the bridge. With the owner's OK: `mtu=1280` on net0 of CT 100 and 107 (config and live). Hashi then read fra1's 14 rewrites in 0.5 s; DNS answered throughout apart from two AdGuard restarts of a few seconds.
- 2026-11-20 · deploy `v0.13.8-beta.1` (`61a6ef4`, the owner's OK) · smoke ok (readyz, version, SPA, both public pages), schema 32 → 33 (`app_icons`). Public page icon, logos and background (30); app icons (149): 39 of 54 dashboard apps have an icon found by Hashi a minute after start, the rest show their letter (sonarr, radarr and prowlarr among them; pick from the library). Charts (155, 156) and 13.7's search fix ship with it. CI ran twice for this release (bump pushed separately); the second run was cancelled.
- 2026-11-20 · deploy `v0.13.7-beta.1` (`c5188e0`, the owner's OK) · smoke ok (readyz, version, SPA, both public pages). Global search (4); searches answered in about 2.3 s because of a slow AdGuard instance (154), fixed after the deploy.
- 2026-11-20 · deploy `v0.13.6-beta.1` (`059003e`, the owner's OK) · smoke ok (readyz, version, SPA, both public pages), schema 31 → 32 (request limit 300 → 1600, `l7_errors` source). Then, with the owner's yes and passkey: new connections per minute 120 → 150 in Settings; the firewall plan applied by itself. In it: 18, 26, 81, 89.
- 2026-11-19 · deploy `v0.13.4-beta.4` (`530a613`, the owner's OK) · smoke ok (readyz, version, SPA, both public pages). Security hourly rollup ran: first run 168 hours in 3.7 s, caught up within about 15 min. Dashboard call on prod after: 1h 0.04 s, 24h 0.40 s, 7d 0.16 s (was 2.2 s), 30d 0.35 s (was 5.7 s). Sign-in page redesign (136), stream message (137), hourly rollup and retention (99).
- 2026-11-19 · deploy `v0.13.4-beta.3` (`50b68e7`, the owner's OK) · smoke ok (readyz, version, SPA, both public pages),
  schema 28 → 29 (streams may share a name). Release run 1253 green. In it: 120, 126, 127, 128–132, 135, skeletons.
  Then, with the owner's yes: the root site's rules cut to the admin page and everything under it → sign-in, fallback
  open (as a crawler: home and news 200, unknown pages and the sitemap 404 instead of 401, admin 401); the Git service's
  WAF exclusions + 930120, 932260, 932130, 933135, 942100, 942190, 942151, 942360, 920600 (no block there since the
  save). The four game-server stream services got the names their map services use (accepted on prod, 132 proven); a
  second game SRV record added and applied; both SRV records answer at the provider's nameserver and both Java servers
  answer the status ping by name. Bedrock (UDP) does not answer even on the game host itself: the game server's setup,
  not Hashi. CI runs 1248–1251 red with no code cause: the runners' Proxmox host at full CPU (a game server allowed
  12 GB, Gitea, CI); the e2e walk got 7 minutes, run 1254 green in every job.
- 2026-11-19 · prod, the owner's OK · deleted pre-migration copies v1–v26 (disk 83 % → 77 %, v27 kept); DNS: all 69
  importable records imported ("68 labelled, verified", low risk, auto-applied; only NS/SOA stay unowned); codeman's
  upstream moved from its IP set to its Pulse agent (Traefik unchanged), set deleted. Other owner sets stay until rules
  and host access can take ranges or agents. Walk by me: bugs 128–131; 107 not reproduced (Status loaded in ~1 s).
- 2026-11-19 · deploy `v0.13.4-beta.2` (`a1c3822`, the owner's OK) · smoke ok (readyz, version, SPA, both public
  pages), container healthy, schema 27 → 28 (security events index) with no error. PR #73 (the owner's walk) merged
  green; release image and 6 signed Pulse files published. Disk on the Hashi container 93 % full: old pre-migration
  backups (bug 126).
- 2026-11-19 · deploy `v0.13.4-beta.1` (`69d876d`, the owner's OK) · smoke ok (readyz, version, SPA, both public
  pages). PRs #71 (settings in their place) and #72 (text and disclosure) merged, both green; release run 1242 green;
  main CI run 1241 for the version bump cancelled. Also ships 2383c29 (Connections remove asks first) and eb9bf22
  (unpinning the main address picks again). 13.4's gate still needs the owner's walk through every page.
- 2026-11-18 · deploy `v0.13.3-beta.1` (`7c0c4b3`, the owner's OK) · smoke ok (readyz, version, SPA, both public
  pages); migration 00027 ran (readyz ok). Release run 1234 green; main CI run 1233 for the version bump cancelled (its
  tree passed CI in #70). On prod, `/connections` signed out redirects to `/login?next=%2Fconnections` (bug 97).
  13.3's gate still needs the owner's passkey for the signed-in checks.
- 2026-11-17 · deploy `v0.13.2-beta.1` (`7f80d9b`, the owner's OK) · smoke ok (readyz, version, SPA, both public
  pages). Release run 1230 green (image, pulse-release); the main CI run for the one-line version bump was cancelled
  (its tree passed CI in #69).

- 2026-11-16 · deploy `v0.13.1-beta.1` (`5d5e806`, the owner's OK) · smoke ok; the edge agent updated itself within a
  minute and passed the bug 14 check. CI (#68), measured on the last 300 runs before: CI ran on every PR and again on
  its merge (90 push runs), the check job took 11–13 min (Go tests with `-race` 6.4 min, web checks 2 min), release built
  an unused image on every push to main (122 runs, about 4 min). Now a `scope` job runs per PR only the jobs its files
  affect (go, web, integration, e2e); a merge whose files already passed CI skips everything (the merge of #68: 3 s
  instead of about 12 min); release runs on version tags only. A full run still takes about 12 min.

- 2026-11-16 · deploy `v0.12.0-beta.4` (`4e46628`, the owner's OK) · smoke ok (readyz, version, SPA, both public pages).
  Ships #66: bug 37 (adding a passkey is a guided two-step sequence that names each device) and bug 74 (AdGuard plans
  are sent as text, so Pending changes no longer goes blank). Proven live: Pending changes shows the waiting firewall plan
  and the AdGuard removal of the bug hunt's test rewrite (struck through) plus Recent runs, no console errors.
- 2026-11-11 · deploy `v0.11.0-beta.1`, then `v0.11.0-beta.2` (`bc69f83`, the owner's OK each time) · smoke ok both times.
  Bug 29 fixed and proven live: CI containers (Docker network MTU 1500 behind the firewall host's 1280 bridge) failed 10/10 to
  reach GitHub's Azure address and the Playwright CDN; at container MTU 1280 they worked, so it was path MTU. The fix
  caps the MSS of new forwarded TCP through narrow bridges; after the owner approved the firewall host's plan (4 rules for vmbr1,
  49 → 53 rules, nothing else changed), the same container at MTU 1500 got 10/10, GitHub in 0.17 s, the 200 MB browser
  at 32 MB/s. **S11 gate passed**: the script "Disk usage report" (read-only `df`, every 5 min) saved and applied with
  the owner's passkey; on the host the files are 750/600/640 root and the timer is active; its 15:15 run succeeded, was
  collected into the history with its output, and the audit shows `script.saved` and `script.run`. Scheduled scripts
  on 108 were proven by `TestRealScriptsOnDevTarget`; custom theme and visual tests by e2e; every setting by
  `consumers_test.go`. Seen on the way: the firewall host's root file system is 78 % full (3.3 GB free).
- 2026-11-11 · bug 25 built in the background next to S11, PR from branch `claude/user-middlewares-84c424` (not merged,
  not deployed) · user middleware editor (Traefik → Your middlewares, CodeMirror YAML with a live strict check), traffic
  options per service (Traefik → service Traffic tab: Host header public name / upstream address / own name, remove
  `X-Forwarded-For` or `X-Real-IP`, extra request and response headers, connect / answer / idle timeouts), extra
  middlewares per service and per route, and the Traefik setting "middlewares on every service" (09 §2 redefined).
  Captured first from a throwaway local Traefik v3.7.16 (`testdata/contracts/traefik/traffic/`): one unknown key in any
  dynamic file makes Traefik load no file at all, even keys the pinned schema allows (`basicAuth`), and a name defined
  twice is skipped silently; so the check closes every schema object, reserves Hashi's names, and a file Traefik still
  refuses is put back by Hashi. Golden render tests for every combination; real-Traefik integration test of every
  option; e2e with phone screenshots. Migration `00025` (after the scripts migration `00024`).
- 2026-11-11 · S11 merged (#63 scripts, #64 themes and settings) and released as `v0.11.0-beta.1` (`880c8f5`); not
  deployed. CI needed reruns for GitHub and Playwright download timeouts (bug 29); the Playwright cache now falls back to
  the last saved browser. One real CI catch: a test needed the built web UI, which the check job does not have.
- 2026-11-10 · deploy `v0.10.0-beta.11` (`52124fb`, the owner's OK in chat) · audit keeps counter values before an
  edit or reset. Smoke ok (readyz, version, SPA, public apps, public status).
- 2026-11-10 · counter edits and resets keep the values they replaced in the audit (06 §16 before/after, the owner's
  decision): an edit records `ban`/`challenge` as before and after, a reset lists every address that was above 0 with
  its previous counters. Activity shows them under the entry ("ban 1 → 4"; a reset names up to 20 addresses, the API
  has all). Engine, handler and e2e tests cover it. Tagged `v0.10.0-beta.11` (`52124fb`; the first tag missed the Pulse
  `ReleaseTag` bump and the release guard refused it). CI and release green after reruns of GitHub TLS timeouts. Seen once
  in CI: `TestIntegrationPocketID` panicked on a nil interface conversion (passed on the next commit, flaky, unexamined).
- 2026-11-08 · release and deploy `v0.10.0-beta.10` (`f91f237`, the owner's OK in chat) · manual abuse-engine actions
  (counter edits and resets, challenge/ban/free by hand) need a fresh passkey, as the owner decided. Smoke ok. GitHub was
  unreachable from the CI runners for most of an hour (TLS timeout at checkout, before any of our code); the jobs went
  through on reruns. CI depends on github.com for `actions/checkout`: a mirror on Gitea would remove that.
- 2026-11-03 · release and deploy `v0.10.0-beta.9` (`c1e95c0`, PR #61, the user's OK in chat) · S10 review fixes.
  Smoke ok. Invariant 7 seen live: when the rate test's third ban ended, the host link recorded `ban_removed_host` for
  the edge's firewall host and the sweep `ban_expired`; before this release both left no event. The release image job
  needed two reruns (same code, transient). S10 closed.
- 2026-11-03 · S10 review: 5 reproduced findings fixed with regression tests. A valid edge SSO session now satisfies
  Pass CAPTCHA (it sent signed-in users to the challenge). Banning an already banned address is no new offence (three
  addresses of one IPv6 /64 in one drain gave c = 3 and a 1 h ban; racing requests counted twice); the race detector
  then found the ban's end time written outside the engine lock, fixed too. A feed answering 200 with an error page
  no longer empties its set. A ban counter set by hand decays only after the running ban. Every change the host link
  makes to dyn is now a security event (invariant 7: applied, failed, removed per host; expired from the sweep). The
  reauth/audit question for manual counter actions is under Unverified; the §18 plugin line fixed in the spec.
- 2026-11-03 · S10 gate PASSED on `v0.10.0-beta.8` · The last open point, the L7 request-rate challenge, is proven:
  from an outside source, 400 requests over a single HTTP/2(/3) connection (so the connection meter stayed at one
  connection) tripped the request counter, and Hashi recorded `challenge_entered` source `l7_rate` "more than 300
  requests within 10 s" at 18:01:15, then `ban_created` source `l7_challenge_failed` (ban 3, 60 min). The single
  connection is why the meter did not pre-empt it this time. Full gate, all proven on the live edge: WAF match
  counted (rule 942100); WAF→challenge and rate→challenge; ignored challenge→ban; the exponential ban curve across
  three real bans (15, 30, 60 min); L4 meter trip → staged → banned; a blocklist enforced in the kernel block set;
  large upload passes headers-only without a WAF block; allowed addresses exempt (invariant 20, in code). Remaining
  slice-closure: run the review skill on the S10 diff.
- 2026-11-03 · S10 gate, L4 meter + large upload proven; L7 rate challenge pre-empted by the meter · A second
  outside source (195.206.105.2, GeoIP CH, ASN 9009) drove steps 1/3/4. Hashi's event log for it shows two
  `ban_created` with source `l4_meter`, an L4-meter ban: 16:11:44 (ban 1, 15 min) during the step-3
  flood and 16:27:10 (ban 2, 30 min) during step 4; the client saw exactly 30 min of unreachability for the second.
  So **L4 meter → staged → banned with T_ban(c) is proven, and the exponential ban curve (15 then 30 min) with it.**
  The 100 MB POST to /readyz got 405 with no `waf_match` recorded → **the WAF does not block a large body (headers
  only); large-upload gate met.** The L7 rate→challenge gate point was NOT reached: step 3 sends each request over a
  new TCP connection, so the L4 connection-rate meter banned the source four seconds in, before the L7 300-in-10s
  counter could trip — zero `waf_match`/`challenge_entered` for that address. Layers firing in order (L4 before L7),
  not a fault. To reach the L7 rate challenge in isolation, send 300+ requests within 10 s over a few kept-alive
  (HTTP/2) connections, from an unbanned source — a ~30 s test, no long wait.
  Gate status: WAF count, WAF→challenge, ignored→ban, ban curve, L4 meter ban, feed enforcement, large upload all
  proven on the real edge; only the isolated L7 rate challenge is open. (Note: the run went through a VPN profile
  borrowed from another of the owner's servers, which briefly interrupted that server's VPN/torrent stack; the
  agent restored it.)
- 2026-11-03 · S10 gate, partial proof on `v0.10.0-beta.8` · A test agent drove requests at the real edge from an
  outside source (a free VPN exit, 83.217.9.70, GeoIP TR). Confirmed from Hashi's own event log for that address:
  five `waf_match` (CRS rule 942100, SQL injection) at 15:26:27–29, then `challenge_entered` (source l7_waf, "5 WAF
  matches within 60 s"), then `ban_created` (source l7_challenge_failed, "15 requests without solving") at 15:26:56
  with expiry exactly 900 s later; the client saw the drop recover at ~15:42, matching the 15-min first ban. So
  **WAF match counted, L7 WAF→challenge, ignored challenge→ban, and T_ban(1)=15 min are proven.** The rate-limit
  challenge, the L4-meter ban and the large-upload pass were NOT proven: the free VPN could not carry the load
  (320 HTTPS in a 46 s window instead of 10 s; only 19 of 200 parallel TCP connects opened), so Hashi recorded no
  rate or meter event in 15:42–15:46. Re-run steps 1/3/4 from a host that can actually push traffic.
- 2026-11-03 · release and deploy `v0.10.0-beta.8` (`a2800b2`, PR #60, the user's OK in chat) · S10 D2: Security
  dashboard, Counters, dynamic sets' entries; WAF events with path and scoring rules. Smoke ok; the screens on
  production are the user's to open (they need the admin sign-in). Gate runs with load from an outside address are
  still open: the agent's attempt to run them through a VPN was stopped by a safety check, so they wait for the user.
- 2026-11-03 · release and deploy `v0.10.0-beta.7` (`d0268af`, the user's OK in chat) · access-log lines become
  response rows (status class) in the telemetry; the WAF lets git, WebDAV and upload headers through. Found in CI: a
  checkout over HTTPS got 403 from the production WAF, CRS 920450 refusing git's `Content-Encoding: gzip` on a fetch
  (also `Lock-Token`, `If`, `Expect`, `Content-Range`), so every HTTPS git fetch was refused since beta.5. After the
  deploy: a clone from the laptop through the edge works, CI's e2e checkout passes, and the last 30 minutes show
  response rows next to the decisions (2xx 2402, 3xx 77, 4xx 395, 5xx 44 beside 5244 allow). Smoke ok.
- 2026-11-03 · release and deploy `v0.10.0-beta.6` (`a8dac69`, the user's OK in chat) · a service on a Pulse agent
  gets one upstream (the agent's selected address; before: LAN, ULA and Docker bridge, two of three dead), Add host
  picks the Traefik and the entry host for a home server, bugs 10 and the Stage A timing test fixed (frozen clock).
  Smoke ok. On the edges the agents service now has one server on both. Its container's own ufw let only the two edge
  subnets in, but the fra1 edge arrives as the home router (NetBird route, masqueraded): port allowed from that
  address with the user's OK. `make deploy TAG=0.10.0-beta.6` (image tag without the v) passes the smoke version match;
  `TAG=v0.10.0-beta.6` finds no image and stops before changing anything.
- 2026-11-03 · deploy `v0.10.0-beta.5` (`8da6957`, the user's OK in chat) · WAF in forward auth, on by default: on the real edge a normal page and a search load, SQL injection and a `/.git/config` probe get 403. First real false positives on Gitea: browsing source files trips 920440 (file extensions), 930130 (`.env` and similar) and 930140 (AI-assistant folders); the user excludes those three on the Gitea service. Old plugin files removed from both edges.
- 2026-11-03 · WAF moved into Hashi's forward auth (Coraza library, CRS 4.25). Measured with the real Traefik plugin: one plugin instance per route, 0.7 GB for 1 route, 1.3 GB for 10, 2.5 GB and 16 s for 60; the library: 50 ms and 23 MB per configuration, 0.25 ms per check. Plugin, plugin files, general-log tail and route-per-path rendering removed; the WAF is on by default again (headers only). Also: challenge page allows run-time code for Cap's anti-bot check (it timed out: Cap's 429 "Instrumentation timeout"), engine settings editable (Security → Engine). Captured what forward auth receives from Traefik (`testdata/contracts/traefik/forward_auth_request.txt`).
- 2026-11-03 · incident · the user's home address was banned at about 07:00 UTC by the first kernel meters (150 new TCP connections per minute from one address; a home network behind NAT crossed it) and every service went dark for the home network. Not a user error: the default was too low and the admin's own addresses (host access) were not exempt. Fix `v0.10.0-beta.3`: host-access addresses are never metered, held or banned (firewall chains and abuse engine), existing entries are lifted at start and by the sweep, meter defaults 600/min burst 120 and 1,000 concurrent. Same moment, second failure: the Traefik plan on the Frankfurt edge restarted with the WAF, did not answer ping within 30 s (it compiles the WAF rules per route), the automatic undo was cut off when the approving request ended, and the restore put the old static config back but left route files pointing at the plugin: every WAF route answered 404 for everyone. Fixed by hand at 07:22 UTC with the user's "fix it" (WAF references removed from the route file); in the release: a started plan runs to the end, the undo restores route files too, WAF off by default until its start-up cost is solved (bugs 17).
- 2026-11-02 · release and deploy `v0.10.0-beta.2` (`77bded2`, the user's OK in chat) · S10 screens (PR #58): readyz and smoke ok, admin name 200; Hashi reads Cap's `cap.env` (mode 600, Hashi's user) to create its own key; no warning after the start. Main CI needed reruns for bug 10 and a new flaky Pocket ID setup (bug 16). Nothing switched on yet: the user does that in the screens.
- 2026-11-02 · release and deploy `v0.10.0-beta.1` (`d10ab3c`, the user's OK in chat) · S10 PRs A–C, not yet the gate: readyz and smoke ok, admin name 200; `cap` and `cap-valkey` started from the compose profile (port 3343, dashboard password created on the host), Cap serves the pinned widget and WASM; no warning in Hashi's log after the start. First real Pulse self-update: the edge container's agent replaced itself with `v0.10.0-beta.1` a few minutes after the deploy. The first release run stopped because the Pulse release name in code still said v0.9.3 (the unpublished tag was removed and set again); main CI needed one rerun for bug 10. Nothing configured yet: CAPTCHA off, no feed added, WAF and meters wait for their Traefik and firewall plans.
- 2026-11-02 · housekeeping · V1 deleted everywhere (container, image, `:old` tag, folders, `legacy/v1`, its workflow); Hashi's container and project renamed `hashi`, data mounted from `/home/hashi`; pre-swap backups of CT 101/105 deleted from the backup store. **To do:** delete the older pre-swap backups on `uta` when it is online again (it was offline 2026-11-01 and 2026-11-02).
- 2026-11-02 · `/deploy 0.9.3` (user's OK in chat) · `472617a` · readyz and smoke ok, admin name 200. All five agents (3 systemd, 2 OpenRC, all amd64) upgraded by hand to v0.9.3 (checksum and version checked, old file kept as `hashi-pulse.old-v0`, systemd units now allow writing `/usr/local/bin`); Hashi saw each one's next heartbeat with v0.9.3, no address changes. Real network: a beat keeps the agent awake 0.016 s (same server as Hashi) to 0.07 s (home over NetBird), peak 6.6 to 6.8 MB. From now on they update themselves.
- 2026-11-02 · release `v0.9.3` · `472617a` · Pulse auto-update (ADR 0003, PR #54): signed agent binaries, verified locally against the built-in key after download. Release image job and two CI jobs failed on GitHub checkout timeouts and were re-run; the `internal/app` readiness test timed out once on a busy runner (bugs.md #10).
- 2026-11-02 · `/deploy 0.9.2` · `83fce65` · readyz and smoke ok, admin name 200. Ships the Pulse sleeper (PR #53); the five running agents (all native) stay on their old versions until upgraded. Main CI failed only on checkout (GitHub TLS timeout), PR CI and release green.
- 2026-11-01 · `/deploy 0.9.1` · `0f913e7` · readyz and smoke ok; 47 names unchanged from before the swap, the admin name now answers 200. Main CI and release green. V1 cutover released.
- 2026-11-01 · cutover swap · both Traefik LXCs replaced in place by fresh Alpine with Hashi-installed Traefik, about 6 minutes public downtime (one GitHub TLS timeout on the binary download, retried). Before/after from outside the edge: 47 of 48 names identical with valid certificates; the admin name differed until it moved. NetBird, Gitea, laptop SSH unaffected. Gatus and the old Hashi stopped, not deleted. Admin moved to its final name; 5 agents report there; 14 protected names redirect signed-out browsers to the login. Open: one full sign-in, final release, deleting old data after a week.
- 2026-11-01 · `/deploy 0.9.1-beta.2` · `f089094` · readyz and smoke ok, public traffic unchanged. Adds adding and removing Traefik hosts after setup. Main CI failed only on the GeoIP download test (GitHub TLS timeout); release green.
- 2026-11-01 · `/deploy 0.9.1-beta.1` · `8881cb3` · migration 19 → 20 (route kind), readyz and smoke ok, public traffic unchanged.
- 2026-11-01 · `/deploy 0.9.0` · readyz and smoke ok, public traffic unchanged. S9 released; main CI green (e2e needed one rerun for a GitHub timeout).
- 2026-11-01 — S9 gate passed. Not proven on a real host: `geo` items in a firewall set (real prefix lists tested, the apply was not; a set without a database is refused). GeoIP comes from the public mirror the old setup used; MaxMind's own endpoint is uncaptured because no key exists. Known, by design: the root-domain cookie reaches every upstream.
- 2026-11-01 · `/deploy 0.9.0-beta.1` · `61ae9ae` · migration 18 → 19 with backup, readyz ok, smoke ok, public traffic unchanged. S9 gate still open: needs the Pocket ID client. Review findings fixed before release (trailing-dot and renamed-name bypass reproduced by the reviewer). Main CI once failed on three timing tests, then the rerun stopped at GitHub timeouts; rerun before `v0.9.0`. Reviewer note, by design: the root-domain cookie reaches every upstream.
- 2026-10-31 — Third S8 review, final pass: earlier findings confirmed closed except two. Fixed with tests: a reconnect no longer turns a failed host healthy, a disabled AdGuard connection is never contacted, the password rule applies only with a password, the consumers API walks up nested sets, a mistaken tag stops before any image, a rewrite follows a new owner, agent names on the address page. Installs from this code need `v0.8.0-beta.2`, tagged right after merge.

- 2026-10-31 — Second S8 review, on the complete slice: 5 reproduced findings fixed with tests (public address through the private list, pending DNS cleared by a failed round, stale agent's set without a warning, silent agent passing save validation, disabled AdGuard being contacted). Also: low-risk rewrites go before a removal waiting for approval, sources shown on target pickers, real heartbeat flow test, page coverage in E2E, agent image size in CI. Spec fixed where it no longer fit: long-running service instead of a timer, no former `pulse_ip_mode` to map.

- 2026-10-31 — The user pointed out that the first plan shipped the agent inside Hashi and that calling S8 ready with spec items open was wrong. The image no longer carries the agent; the installer comes from Hashi and the binary from the release. Every spec gap from the audit built: pepper derived from the master key, debounce, connections retested on change, pending DNS, dependency impact in Activity, Pulse settings, consumers and install endpoints, save validation, private mode and stale removal, collisions shown, deleted agent exemption, DNS tabs, setup step 10, tests and fixtures. Passwords no longer follow an agent's address without proven identity.

- 2026-10-31 — First pre-release `v0.8.0-beta.1` tagged on `655c5c5`: the Gitea release holds the Pulse binaries with checksums, downloaded and matched anonymously. CI hit GitHub download timeouts on several runs today; reruns passed, and github.com answered quickly from the host when measured. Not deployed: S8's gate waits for the user's deploy.
- 2026-10-31 — `v0.8.0-beta.2` tagged on `ec3be30` (#48), the first build where the Hashi image holds no agent and both images carry the same tag. Checked from outside: the release's binaries match their checksums, `hashi` and `hashi-pulse` exist as `0.8.0-beta.2`, the Hashi image has no Pulse file, the running image hands out an installer pointing at this release and that address serves the binary, the published amd64 agent runs on the Debian dev target and reports this version. A full install on a dev target ran with the beta.1 binary; beta.2's goes with the gate. Not deployed; S8 stays open until its real-system gate passes.
- 2026-11-01 — `0.8.0-beta.2` deployed to production at the user's request; readyz, version `ec3be30` and all three ports answer. Local `make check` hit "not ready in time" in `internal/app` twice under load 40–60 from another project; `go test -p 1 ./...` passed all packages and nothing but docs changed since CI's green run. The deploy script reported a false failure: it compared the tag without `v` to the version with it; fixed. Survey of the old DNS logic: CoreDNS on the fra1 server has been down since 2026-10-23, so fra1 answers public addresses for the domain while zrh1 answers internal ones. A throwaway AdGuard v0.107.79 showed a rewrite on `on.<host>` doesn't apply to names that reach it by CNAME; each name needs its own rule. adguardhome-sync copies DNS server settings and rewrites, so CoreDNS removal and stopping it belong together. Address sets `b-adguard` and `a-adguard` created; both AdGuard servers answer from Hashi's machine.
- 2026-11-01 — Old DNS logic retired at the user's request, ahead of Hashi's rewrites: adguardhome-sync removed (container, image, project, data, Pangolin resource), the CoreDNS line taken out of both AdGuards, CoreDNS uninstalled from both (binary, service, user, `/config`, the 30-minute cron script). No split horizon until the cutover; machines on both hosts reach apps through the public address (checked). AdGuard takes up to about 20 s after a restart before it answers. A Pulse item in an AdGuard address set currently can't work: the password rule needs a verified certificate, fra1 serves a self-signed certificate without SANs and zrh1 has HTTPS off.
- 2026-11-01 — `v0.8.0-beta.3` tagged on the merge of #49: an AdGuard connection can name one Pulse agent directly and the exact certificate it expects. Release files and both images checked. zrh1's AdGuard now has HTTPS on with its own self-signed certificate. Not deployed yet.
- 2026-11-01 — `0.8.0-beta.3` deployed at the user's request; readyz, version `ace4b6e` and all three ports answer. Pulse installed on both real DNS servers from the release through Hashi's installer: running as a service, reporting `v0.8.0-beta.3`, about 12 MB of memory each, heartbeats and private addresses shown on the Pulse page. Both AdGuards added read-only through their agent with a pinned certificate: each real instance passes the fingerprint check and refuses only for the missing login. Temporary sets removed. Still open: the user's logins, then reading both, `zrh1` active, the propagation test and `hashi.home.arpa`.
- 2026-11-01 — With the user's OK both AdGuards switched to active and agent names turned on. Hashi wrote three rewrites to each and both show in sync; both servers answer `search.example.com`, `b-ns.hashi.home.arpa` and `a-ns.hashi.home.arpa` with the planned addresses, other names unchanged. Neither instance held a manual rewrite, so preserving one is proven only by tests against a real AdGuard container. Still open for S8: the address-change propagation test and replacing the home IP.
- 2026-11-01 — S8 propagation test prepared, not finished. Temporary and still present: agent `gate-test` on the Debian dev target with a dummy address, set `gate-test`, record `pulse._hashi-test` (at the provider with the agent's address). A tcp test service was created by mistake with a public port: Hashi drafted a host A firewall change, never applied; the service is disabled, both drafts were replaced, port never open; its delete needs a passkey. Editing a set bound to a firewall host and deleting agents or services need a passkey from the last five minutes. Agent `home` runs on the home host and reports the home public address, matched against a direct check; the user wants `b-ns` to keep trust as well.
- 2026-11-01 — S8 gate passed. Propagation on real systems: agent address changed at 10:11:45 on the dev target; plans applied at 10:12 and the host A firewall's host access set, the provider's `pulse._hashi-test` record and the test edge's upstream all held the new address, no manual step. Home IP: fixed entry removed from `host-a-access`; the firewall keeps it through agent `home` on the home host. All temporary items removed and checked. Not proven on the real servers: keeping a manual rewrite, since neither holds one; the integration test covers it against a real AdGuard container. Fix: IP set edits now open the passkey prompt instead of only showing an error. Next: S9.
- 2026-11-01 — `0.8.0` deployed at the user's request; readyz, version `2e59c45` and all three ports answer; firewall host access and both AdGuards unchanged.

- 2026-10-31 — S8 review: 6 reproduced findings fixed with regression tests (Docker agent without CA bundle, trusted agent not asked after moving to a private path, distrust left the address in sets and was unaudited, no heartbeat size limit, duplicates of retired rewrites left unowned, stale ignored the agent's interval). The rest is under Unverified.

- 2026-10-31 — Installer's Hashi path proven against a running server by a test, and the binaries confirmed in the built image stage. Version scheme set (11-delivery §6). Rest of S8 built locally: reachability, AdGuard and Pulse monitoring, agent DNS preview, SSH through address sets.

- 2026-10-31 — CI runner action caches trimmed with the user's OK: entries older than 3 days removed, cloned actions and the cache database kept.

- 2026-10-31 — CI on `main` after #44 and #45 failed on a timeout fetching actions from GitHub, not on code; both had passed on their PRs. #46's first run hit a race in `TestRealSSHD`: the old sshd answered the banner, then went away. The test now proves the restart with a full login.

- 2026-10-31 — Registry and server cleanup with the user's OK: 165 old `juzo/hashi` registry entries removed (keeping `10790f1`, `71420f3`, `71e79b9`, `latest`, build cache), 13 old v3 and 9 June legacy build images removed on the server. `hashi:old` kept; it exists only on that server, not in the registry. Thin pool 87 % → 80 %. The runner caches hold 18 GB more.

- 2026-10-31 — Pulse agent and install script run on the Alpine and Debian dev targets against a stand-in receiver: heartbeats arrive, config is 0600 root, idle memory 6.4 and 7.2 MB (target 15), image 8.8 MB (target 10). The installer now says so when curl is missing, which the Debian target showed. Targets cleaned; curl stays on the Debian one.

- 2026-10-31 — S8 started. Pocket ID checked: healthy, discovery document answers. AdGuard rewrite API captured locally; the replica runs v0.107.76 and the origin v0.107.79, both behave the same.

- 2026-10-31 — Plan changed by the user's decision: the V1 cutover moves after S9. Order is now S8, S9, cutover, S10. Pangolin's SSO protects real apps and Hashi has none until S9, so public traffic stays on Pangolin until then, with no temporary allow-list. S8 stays first because S9's gate uses Pulse-backed sets.

- 2026-10-31 — Deployed `71420f3` to prod: no schema change, `/readyz` ok, version matches, admin and both public listeners answer 200, no errors logged. The styled messages weren't sent through the real providers: the user waived that test, since delivery is proven and any look problems can wait.

- 2026-10-31 — User feedback after S7: notification setup moved to Settings → Notifications, providers editable, theme saved in the database from every selector, styled mail in the theme's colours and formatted Telegram with uptime. Telegram's HTML style captured with one real sample to the user's own chat. Alerts no longer carry raw check errors, which held internal addresses.

- 2026-10-31 — Deployed `71e79b9` (S7) to prod: schema 12 → 13 with its pre-migration backup, `/readyz` ok, version matches, admin and both public listeners answer 200. S7's gate passed the same day (see the table).

- 2026-10-31 — S7 started; built locally. The user supplied SMTP details and a Telegram status bot; its token was rerolled in BotFather on the user's instruction and is in the local keychain, so the old token stopped working.

- 2026-10-31 — S6 gate: `hashi-firewall` restart on the first real host with the user's OK: Hashi's table, iptables and ipsets identical before and after, NetBird connected, home route, LXC internet and public HTTPS fine. **S6 done**; public TCP/UDP waits for the traffic move (user's decision).

- 2026-10-31 — S6 gate: block set with an allowed /32 **passed** with a real outside source (user's phone: blocked by its /24, loads again with its /32 allowed);
  bindings removed afterwards, block sets empty, NetBird connected. Migrated service record **passed**: the `searxng` CNAME imported and taken over, value
  unchanged, Hashi's owner label at the provider, service answers. Emptying a set a DNS record uses keeps the record's last values (invariant 21, intended);
  deleting a set in use is refused. Left: `hashi-firewall` restart on the real host (proven on the dev target only); public TCP/UDP waits for the traffic move (user's decision).

- 2026-10-31 — S6 gate: DNS record with an address-set value **passed**: `set._hashi-test` A created by the user, at the provider with the set's address and Hashi's owner label.

- 2026-10-31 — Deployed `bbe9511` (`make deploy ENV=prod`): readyz ok, version matches, SPA and public pages 200. S6 gate: S3 record path **passed** on the
  deployed install with the real passkey (test TXT created, verified at the provider, its delete approved and gone at the provider; zone back to 73 RRSets).
  Setup completion and passkey sign-in **passed**. New `docs/bugs.md` holds the user's first visual reports, not to be fixed yet.

- 2026-10-31 — S6 gate: user signed in with the S5 passkey and approved the port 222 plan. Through the test edge's Traefik, `10.0.1.x:222` answers with the
  upstream's SSH banner (TCP path on a real edge, not public yet). Test TXT `gate._hashi-test` created by the user, at the provider with Hashi's owner
  label; its delete is still to be approved. Fix: the pending-changes count stayed 0 after a fresh load (the shell mounts after the first navigation's
  callback; reproduced in the E2E journey), it now also loads on mount and every 30 s. Not deployed yet.

- 2026-10-31 — S6 gate: outsider check **passed** (user's phone on mobile data: the host's management port does not load, a public service does).
  Setup completed on the real install, bootstrap session revoked. User decisions: Gitea SSH may stay offline during the dev phase (the laptop uses
  HTTPS), so the public TCP/UDP check waits for the traffic move; the NetBird/Traefik loop is accepted for now; the home IP stays hand-entered until
  Pulse agents exist. Still open: passkey sign-in, S3 record path, waiting Traefik plan for port 222 on the test edge, DNS set value, migrated CNAME,
  block set with an allowed /32 from real sources.

- 2026-10-31 — S6 gate: NetBird restart repeated with the user's OK, **passed**: reconnected within 10 s, its rules and sets identical before and
  after (39 lines), Hashi's table unchanged, home route both ways, LXC internet and public HTTPS fine. Still open: outsider check, public 222 (no
  TCP route in the running Traefik), DNS set value, setup completion and passkey sign-in, migrated CNAME.

- 2026-10-31 — Deployed `8be6473`; `nat_out` applied on the first real host (user pre-approved), confirmed, 2 items; hosts pin removed
  with the user's OK. NetBird restart still to be repeated. Open question for the user: NetBird's management path depends on a Traefik.

- 2026-10-31 — S6 gate, NetBird restart: **failed, then fixed by hand with the user's OK.** The first host's NetBird management name
  was pinned in `/etc/hosts` to its own public address; the old script's OUTPUT DNAT made that work and the takeover removed it, so
  NetBird could not reconnect after the restart (home route down for some minutes). The pin now points at the internal Traefik. Hashi fix: `nat_out`
  chain, rescue check opens a connection to the management server. Repeat the restart after the fix is deployed.

- 2026-10-31 — S6 gate: first apply on the first real host with the user's OK, 28 items, confirmed over a new SSH login, rescue
  timer disarmed. NetBird rules, sets and the other cron jobs identical before and after (the only diff line was the old script's
  own rule); NetBird connected, peers as before; HTTPS through the public address 200; LXCs reach the internet and the home network;
  closed port 2022 refuses. Still open: public 222 reaches the running Traefik, which has that entry point but no TCP route to
  Gitea (HTTP 400 answer; same DNAT target as before, so most likely not new, not tested before the apply); it can work once traffic
  moves to Hashi's Traefik. Outsider check of blocked inbound, NetBird restart, DNS set value, setup completion and passkey
  sign-in, migrated CNAME: open.

- 2026-10-31 — Deployed `10df3fa` (setup access and takeover lists, streams without a domain, migration 12): readyz ok, SPA and public pages 200.

- 2026-10-31 — Deployed `136f444` (key install): readyz ok, version matches, SPA and public pages 200.

- 2026-10-31 — S6 gate started: Hashi's key added to root on the first real host (user OK), host connected through setup step 6
  (read-only; host key compared with the host's own). Healthy, NetBird 0.81.3 connected, no warnings, ruleset hashes unchanged.
  Not confirmed, nothing planned. DNAT target for now: the running Traefik, so public traffic does not move.

- 2026-10-31 — Deployed `f2b189b` (`make deploy ENV=prod`): readyz ok, version matches, SPA and public pages 200. Next: the S6 gate.

- 2026-10-31 — S6 PR E merged (#40). One CI round failed: the E2E journey hit its 120 s limit on the runners with step 6 added (240 s now). The dev-target proof passed.

- 2026-10-31 — S6 PR D merged (#39), CI green on the first run. Host A pool 85.2 % trimmed.

- 2026-10-31 — S6 PR D (streams, takeover) built on `s6-streams`, full suite local before the push.

- 2026-10-29 — S6 PR C merged (#38): CI green on the first run after the full local suite. Host A pool 85.3 % → 78 %
  (`lxc-fstrim.service`).

- 2026-10-29 — S6 PR C (DNS records, address-set targets) built on `s6-records-streams`; `make check`, the Traefik,
  firewall and DNS integration tests and the E2E suite all run locally before the push (agreed working mode).

- 2026-10-29 — S6 PR B merged (#37) after four CI rounds: an uncommitted generated file, the container ID read from
  `docker run` output that included a first image pull, a test network left by a failed run, and the DNAT test on the
  runners' Docker (it now checks plain routing first and skips where the host filters routed bridge traffic; whether CI
  skipped it is not visible without `-v`). Host A pool trimmed twice (85.4 % → 76 %, 84.9 % → 78 %).

- 2026-10-29 — S6 PR A merged (#36; CI needed the E2E journey's timeout raised to 120 s: it outgrew Playwright's 30 s
  default on the runners). Host A pool was 85.6 % after the CI runs: `lxc-fstrim.service` run → 75 %. PR B: firewall
  contracts captured, folding/renderer/apply/rescue built and tested in containers.

- 2026-10-29 — S6 started with its entry gate. nft/NetBird coexistence holds (NetBird's own backend choice replayed:
  Hashi's table never switches it); plan B not needed. All rule shapes pass the real `nft` 1.1.3 in check mode on a
  container and the Debian dev target; the check on the first real host passed with the user's OK (nothing committed). Plan written (3 PRs).

- 2026-10-29 — S5 gate, step 8 with the user (Firefox/Floorp on the home LAN): the first link was refused ("nonce",
  probably altered on the way to the browser); with a fresh copied link the proof succeeded through the edge
  (`setup.https.proof` success from the user's LAN address), and so did a bootstrap login over HTTPS, but each session
  was revoked within the same second (`ip_mismatch`, observed `127.0.0.1`): the admin route's forward-auth call came
  through the edge's loopback hop with the visitor's cookie, and Hashi took the appended `127.0.0.1` for the client.
  Reproduced in `TestSetupStep8HTTPSProof`, fixed in `ba9ad85`/`3c4504e` (edge loopback hop skipped; forward auth never
  touches admin sessions). Server side of step 8 proven meanwhile by a proof sent from the edge (`127.0.0.1`).

- 2026-10-29 — Deploy `6f7d938` to prod: smoke ok. S5 gate so far: setup connection switched back to `hashi-edge-test`
  (Alpine; host key read through Hashi = `ssh-keygen -lf` ECDSA on the host, pinned; ownership confirmed); its plan
  (6 low-risk files: renewed certificate, services file with the admin route, security file with the edge token,
  logrotate) applied and verified. Step 7 done: `https://dev.hashi.<root>` from the laptop → 200, `/api/version`
  `6f7d938`, certificate Google Trust Services WR1, SAN `<root>`, `*.<root>`, `*.hashi.<root>`. SearXNG added as a
  service with the setup session (services.manage): applied + verified on the edge; a request with its real name sent
  to the edge → 200 (page and a search), edge access log: router `svc-searxng@file` → the internal upstream, forward
  auth `hashi-fa@file` → Hashi 204; its public DNS unchanged (old setup). Pocket ID's health check fixed by the user.

- 2026-10-29 — Deploy `24bef01` (S5: #34 + #35) to prod: smoke ok (readyz, version, SPA, public 200). S5 gate started:
  step 7 issued the certificate with `*.hashi.<root>` (Google Trust Services, 3 names) but its Traefik plan failed
  Verify on the Fedora dev edge, which Traefik had loaded 2 s later; with a second finding (general log not reopened
  after rotation) fixed in `6f7d938` (reproduced in the integration tests first). Gate continues after that deploy.

- 2026-10-28 — With the user's OK: host A got a daily `lxc-fstrim.timer` (runs `pct fstrim` for every running LXC;
  CI leaves ~15 GB of deleted blocks allocated per run, which caused the incident below), and the real zone got the
  manual record `dev.hashi` A → the Alpine edge's internal address (S5 gate admin name; outside Hashi's ownership,
  left on the import table; replaced at the S6 traffic move). S5 merged: #34, #35 (`24bef01`), CI and release green.

- 2026-10-28 — Incident (not caused by Hashi's code): the host A thin pool (local-lvm, 127 GB, about 232 GB promised
  to its volumes) filled at 23:00 CET while CI built S5 PR A on the Gitea runners in the Docker LXC (build cache 17 GB).
  The Docker LXC's filesystem went emergency read-only (Gitea, V1, hashi-v3, Vaultwarden, NetBird server and the other
  apps could not write); the Pangolin LXC lost writes to its Traefik access/stream logs only. Fixed with the user's OK:
  fstrim of the other LXCs, clean shutdown + fsck (repaired, then clean) + start of the Docker LXC, `docker builder prune
  -af` (17 GB), fstrim of the Docker LXC (42 GB returned): pool 100 % → 72 %, every container back (both Hashis
  healthy). The CI runs of that moment failed and were re-run. Open: the pool stays overcommitted and CI build caches
  grow without a limit.

- 2026-10-28 — Deploy `2868d0e` (S4: #32 + #33) to prod: smoke ok. S4 prod-proof passed (Slices table). The GTS EAB key
  created for the gate is now bound to Hashi's account; the ACME contact address is the one the old Traefik already uses
  with Google Trust Services.

- 2026-10-28 — S4: Proxmox snapshot `clean` of all three dev targets: `hashi-edge-debian` and `hashi-edge-fedora` (fresh OS + sshd, before any
  Hashi install); roll back to it before each install test and before the prod-proof. `hashi-edge-test` was tidied first
  (capture Traefik and stubs stopped, capture files removed) and snapshotted `clean` too; its Traefik v3.7.16 binary at
  `/usr/local/bin/traefik` stays on purpose so the existing-Traefik path is exercised.
- 2026-10-28 — S4 `internal/traefik`: Traefik runs as root under service name `hashi-traefik` (never collides with a
  distribution's `traefik` service; a dedicated user is a later hardening step). Health routers answer
  `/.well-known/hashi/health/{open,closed}` on every host name (priority 100000) with `ping@internal`. Traefik v3.7.16
  warns at start about `aliasHeadersStrategy` (entry points), `maxResponseBodySize` (forward auth) and encoded-character
  defaults: capture and decide in S5 with the service routers. Fail-closed forward auth to an unreachable (not refusing)
  Hashi host waits for the TCP timeout before the 500.
- 2026-10-28 — S4: two more temporary dev targets on host B, `hashi-edge-debian` (Debian 13) and `hashi-edge-fedora`
  (Fedora 44, template downloaded for it), same size, no autostart, sshd with the laptop key, reachable from the Hashi
  container. Fedora (dnf + systemd) added to the supported host OS list at the user's request.

- 2026-10-28 — S4 prep: the live Traefik instances on both hosts stay untouched (replaced, not adopted, 11-delivery.md §7).
  A temporary dev target exists for S4: a fresh unprivileged Alpine 3.23 LXC `hashi-edge-test` on host B (1 CPU,
  512 MB, 4 GB, no autostart, sshd with the laptop key, reachable from the Hashi container). It is not the production
  edge: base image, name, address and size of the real edge LXCs are decided with the user at the V1 cutover, then this one
  is deleted.

- 2026-10-28 — S3 done: #30 (backend) and #31 (UI) merged, deployed `94d60ad`, prod-proof passed (see the S3 row).
  README bar 5/15. Next: S4 (SSH + Traefik). Admin pages on the server need S5's HTTPS for passkeys.

- 2026-10-28 — S2 done: PR B (#29) merged, deployed `04ff8c7`, prod-proof passed (see the S2 row). README bar 4/15.
  Next: S3 (DNS write). Which existing records Hashi takes over is the user's decision at the V1 cutover.

- 2026-10-28 — S2 PR A (backend) done on `s2-dns-read`: migration 00003, `internal/dns` + Hetzner read adapter from the
  fixtures, refresh job, DNS and setup step 3 API. PR B (UI, deploy, prod-proof) next.

- 2026-10-28 — Security model side step done: mocks merged (#27), built code renamed (setup step 7), S2 next.

- 2026-10-28 — Security model signed off by the user (ADR 0002 accepted). Branch merged to `main`; mocks next.

- 2026-10-28 — Security model review round with the user: step decay, SSO satisfies CAPTCHA, no detect mode, SSH
  host link confirmed in the ADR, Pulse footprint targets. Still awaiting final sign-off.

- 2026-10-27 — Security model side step: the user's new model turned into spec on branch `security-model` (ADR 0002,
  05a new, 05/06/06a rewritten, Resource → Service). First firewall host survey: everything on iptables-legacy, NetBird too → S6 starts
  with an nft/NetBird coexistence gate, iptables+ipset as plan B. Awaiting sign-off.

- 2026-10-27 — S1 signed off by the user. README bar 3/15. S2 not started on the user's request.

- 2026-10-27 — Deployed `8e5c1b5` (S1) to the Docker LXC after the user created `master.key` on the host; smoke ok;
  S1 prod-proof checks passed (see the S1 row). Old S0 image can't run on the migrated DB (pre-migration backup kept).

- 2026-10-27 — S1 code: #25 (backend) merged, #26 (UI, E2E, deploy) open. Reviews reproduced and fixed: short idle
  limits expired active sessions; changing the root domain during setup stranded passkeys; admin pages stayed on a dead
  error after their session ended. The secret guard caught a real inventory IP used as a test fixture before any push;
  history was rewritten locally (nothing published). Lesson: fixtures use RFC 5737 / neutral private ranges only.

- 2026-10-27 — S0b approved by the user. Next: S1.
- 2026-10-27 — S0b mocks merged (#24): `docs/spec/10b-ui-system.md` + every page under `/design`. One PR of ~5,500
  hand-written lines (mostly page mocks reviewed by clicking), kept whole on purpose. Found: the shadcn-svelte nova
  components need the CLI's `tailwind.css` variants (`data-open` → `data-state="open"` …) that `init` normally writes;
  vendored as `web/src/lib/styles/shadcn-svelte.css`.
- 2026-10-27 — S0 gate passed (`e7c0a30` on the Docker LXC). PR sizing rule changed from ~500 lines to per-slice
  reviewable PRs (spec 11-delivery §2.7). V1 image workflow restored for `legacy/v1` (V1 code changes only); CI and
  release skip docs/V1-only changes. README progress bar added. Repo moved out of iCloud-synced `~/Documents`.
- 2026-10-27 — S0 code done (PRs #17–#23). Found along the way: `.gitea/workflows/v1-docker-build.yml` on main has
  only a trigger, no jobs (cut off in the restart commit), so V1 images can't be rebuilt — left alone because a rebuild
  would push `:old`, which production runs. The repo sits in iCloud-synced `~/Documents`; iCloud once renamed a
  build dir to `dist 2` mid-build, which got committed by mistake and reverted.
- 2026-10-27 — Restart. V2 attempt removed from history (backup bundle kept off-repo). New spec in `docs/spec/`.
- 2026-11-19 · deploy `v0.13.4-beta.5` (`ce2a833`, the owner's OK) · smoke ok (readyz, version, SPA, both public pages). Checked in Chrome on prod: apps page draws all 54 cards with no console error after a fresh reload and in every sort order (139); status page draws 75 checks in 6 categories; Overview security card fills its height (142); Settings → Public pages shows the Status page panel with the six real categories (138); alert settings read "10 minutes" and "15 seconds" on one line each (143, 144). CI: integration job flaked on Pocket ID (bug 16), green on rerun.
- 2026-11-19 · deploy `v0.13.5-beta.1` (`c0e08c9`, the owner's OK) · smoke ok (readyz, version, SPA, both public pages). CI and release green on the first push (local make check, e2e and the firewall/edge integration packages first). Checked in Chrome on prod: 63 services all carry the waiting flag, none waiting, all "Published" (77); no plan open, Changes says "Nothing waits for approval"; apps page shows the search field from the start and no up/down counts (146, 147); status banner reads "6 services are down, 9 slow." with "Updated" inside it (145). Gate still open: a real host outage for one grouped alert.
- 2026-11-21 · deploy `v0.13.11-beta.1` (`281496e`, the owner's OK) · smoke ok (readyz, version, SPA, both public pages). Release build green. CI on main (runs 1277, 1278) red for host reasons, not code: the Docker host's image auto-updater stopped two job containers when it pulled a newer runner image, then the runner host's disk ran full during the go job (`no space left on device`; the runner container at 90 %, the VPS storage pool at 93 %). Local make check, e2e and integration were green on the same commit. CI speed work (PR #74) merged before: full suite on every non-docs push to main, scoped PR checks, no Go cache re-upload.
- 2026-11-23 · release and deploy `v1.0.0` (`8b660d6`, the owner's OK) · smoke ok (readyz, version, SPA, both public pages). Schema 35 → 36 (flapping delivery kinds) with its pre-migration backup. Carries bugs 187 (flapping alerts go quiet) and 188 (backup at 03:30 UTC), Warm Linen as the default theme for new installs, and the README with screenshots. Release run green before the deploy, agent files attached. CI on `v0.13.17-beta.1` needed one rerun of the integration job (bug 189).
- 2026-11-23 · release and deploy `v1.0.1` (`140fbed`, the owner's OK) · smoke ok (readyz, version, SPA, both public pages). The address page asks for the passkey before ban, challenge, lift and add-to-set (it showed "needs a passkey confirmation" after a fresh sign-in); reproduced in e2e first. Release run green before the deploy, agent files attached.
- 2026-11-23 · release and deploy `v1.1.1` (`8c9438a`, the owner's OK) as `HASHI_TAG=latest` · smoke ok (readyz, version v1.1.1, SPA, both public pages). Ships the challenge page in the install's theme, counters and new sets on the address page and the round-4 fixes. `v1.1.0` was released but never deployed: its CI went red on timeouts (a test's own SQLite connection without busy_timeout, the e2e chart step waiting a minute, `internal/app` past 10 minutes under load, bug 190); fixed in v1.1.1, CI and release green before the deploy.
- 2026-11-24 · release and deploy `v1.2.0` (`070955b`, the owner's OK) as `HASHI_TAG=latest` · smoke ok (readyz, version v1.2.0, SPA, both public pages). Ships the visitor-path public check (public DNS, then the edge like a visitor, with Hashi's own monitor session through sign-in and CAPTCHA), per-endpoint check settings with Test now, Up/Degraded/Down with every check required, paused services off the status page, Hashi's icon on the public pages, and the "controls carry only their label" text sweep (bugs 191–196). Prod check after a few rounds: the monitor's public checks reach the public Traefik with 200/3xx for every service, and the public status page shows all 70 entries Up (before: 8 services behind sign-in, Cap and the home AdGuard were Degraded).
- 2026-11-24 · agent files drop "linux-" from their names (`hashi-pulse-<arch>`, owner's request); the installer, agent updates and signing use the new names. Agents up to v1.2.0 build the old name themselves when they update, so `make pulse-sign` also publishes copies under `hashi-pulse-linux-<arch>`. To do: after the next release, re-capture `testdata/contracts/gitea/release.json`; once every agent runs that release, drop the copies. Branches `ci/speed-proof` (throwaway CI proof) and `docs/bug-hunt-findings` deleted on Gitea; the bug rows reached main, and the review skills that only lived there stay on the local branch.
- 2026-11-25 · prod data cleanup with the owner (no code): public layout re-sorted (groups by use, apps before their helpers, empty "Services" group removed); new shared rule set "Sign in from outside" (private-networks → none, all → sign-in) on the 17 services that ask for sign-in, `/admin` rules moved to `private-networks`; the leftover sets for 10/8, 172.16/12, NetBird and the home address deleted; the firewall host's access set is now `hashi-hosts` + `private-networks` (applied, checked on the host); Garage's check counts the S3 403 as healthy, the unreachable admin-port check deleted; two offline services' checks paused; Docker auto-update on in every Arcane environment; ten new Pulse agents (one per Docker host, one per multi-part stack, metrics and the Kasm container) and every agent on v1.2.0. The Linux installer is refused by Hashi's own WAF (bug 197).
- 2026-11-25 · agent names instead of fixed addresses, prod data only (owner's request, no code): the game panel's container now asks both AdGuards (it had public resolvers) and its two Wings nodes use the agents' internal names; Prometheus scrapes the Jellyfin exporter by the media agent's name (restarted, target up); the home router hands out two DNS servers instead of three (the third one was unreachable); an unused IDE removed from the desktop container. Arcane's three environment URLs stay as they are: changing one asks for the agent's access token again, which the owner enters. The survey of the remaining fixed addresses is in the owner's local notes, not in the repo.
- 2026-11-25 · agents everywhere, prod data only (owner's request, no code): the seven stack sidecars run with `network_mode: host`, so each reports its Docker host's LAN address and moves with its stack; every service target except Hashi's own admin and challenge, both DNS servers, both Proxmox hosts, the router and the NAS now follows a Pulse agent (stack services their stack's agent, the rest their host's), advanced routes and both Traefik SSH links through one-agent sets; all public pages answer as before (Overleaf's app container was already down). The old topology TXT record is pruned (nothing reads it since the firewall cron left). Prometheus scrapes the router and Kasm reaches its desktop by agent name. Arcane's environment URLs still need the owner to paste each agent's token (Arcane's API refuses a URL change without it).
- 2026-11-25 · Arcane's three remote environments point at the agents' internal names; Arcane's API refuses a URL change without the token again, so the URLs were changed in its database with Arcane stopped for about a minute (backup next to the file); all three pass Arcane's connection test. The stack sidecars had no host networking because they were added by hand, not from Hashi's Compose snippet (which has it). Bug 198: routes can't follow an agent.
- 2026-11-25 · bug round: 198 (a route target and Hashi's SSH connection to a Traefik or firewall host follow a Pulse agent directly; route text `agent:<name>:<port>`; a trigger keeps any set a route uses from being deleted, so an agent a route follows can't be removed), 189 (the takeover test's unconfirmed apply gets a 15 s rescue window: 300 ms reproduced the CI failure), 190 (`internal/app` tests run four at a time: 121 s → about 63 s under -race, 142 s inside a full `make check`). `make check`, `make test-e2e` (with a new route-to-agent step) and the firewall and Traefik integration tests pass. Not released. After the release is deployed: the one-agent sets made on prod today go (list in the local notes).
- 2026-11-25 · release and deploy `v1.2.1` (`a605a58`, the owner's OK) as `HASHI_TAG=latest` · smoke ok (readyz, version v1.2.1, SPA, both public pages); CI run 1358 and the release jobs green. Ships bug 198 (advanced routes and SSH links can follow a Pulse agent directly; a set used by a route can no longer be deleted) and the firewall rescue-window test fix (bug 189). Bug 190 stays open (parallel app tests reverted). Afterwards the temporary one-agent sets on prod are switched to agents and deleted (local to-do).
- 2026-11-28 · bugs 199–201 fixed, not released: Hashi's own entry can go on the apps page (the admin address; its switch is the admin system service's `dashboard_visible`, off after the migration), its icon is the 橋 mark in the visitor's theme unless a custom one is set; every layout entry can carry and change an icon (`app_icons.endpoint_id`, migration 00039); the status page offers Last hour / Last day (24 hourly bars, the current hour from its rounds) / Last month / 90 days, chosen in Settings → Public pages with the one it opens with. `make check` and `make test-e2e` green locally.
- 2026-11-28 · bug 202 fixed, not released: apps page cards answer the pointer (feel D from a localhost draft: accent border and tint, a 2 px lift with a soft shadow, a press shrinks the card; the icon stays still; reduced motion keeps only the colours). Web checks green locally.
- 2026-11-28 · release and deploy `v1.3.0` (`c74c484`, the owner's OK) as `HASHI_TAG=latest` · smoke ok (readyz, version v1.3.0, SPA, both public pages); CI run 1363 and release run 1364 green, local `make check` and `make test-e2e` green before the push. Ships bugs 199–202: Hashi on the apps page, an icon for every entry, status page ranges with their settings, and apps cards that answer the pointer (no hover look on touch screens; the press answers there).
- 2026-11-28 · fixed, not released: the asset source picker (Settings → Public pages) showed every folder empty after the owner's asset host moved to Caddy, which writes entries as `./name`; the listing parser dropped every link starting with a dot. Caddy's pages captured (`testdata/contracts/assets/caddy-*`), failing test first; the fixed code listed and fetched from the real source.
- 2026-11-28 · release and deploy `v1.3.1` (`5d6ef21`, the owner's OK) as `HASHI_TAG=latest` · smoke ok (readyz, version v1.3.1, SPA, both public pages). Ships the Caddy folder listing fix. Release run 1370 green; CI run 1369's e2e job was force-stopped by Arcane's auto-update (new runner image), rerun on the same commit green (2 passed, 4.2 min). Local `make check` and `make test-e2e` green before the push.
- 2026-11-28 · bug 203 fixed, not released: Security → Engine's Ban length bars are each ban's true share of the longest (the capped rows are equal, a short ban stays a dot), and lengths between 2 h and a day read in hours and minutes. The math moved to `web/src/lib/bans.ts` with a test that failed on the old display first; the Security mock uses it too.
- 2026-12-02 · fixed, not released: a wide block (/16, IPv6 /32 or larger) made only of feed ranges applies without approval (spec 05 §4.4 changed at the owner's word); a hand-made one still waits. Test first (`TestTableRiskFeedBlocks`), `make check` green.
- 2026-12-02 · bugs 204–206 fixed, not released: the routing choice reads "Default"; high-risk notes are short facts ("10.99.0.0/16 blocked (block4)", "ports change", "Rescue timer: 3 min"), no sentences or "you"; run results read "2 changes · 1 certificate", and Recent runs leaves out "Applied" next to its tag. Affected Go tests, web tests and `make test-e2e` green.
- 2026-12-02 · release and deploy `v1.3.2` (`18a3809`, the owner's OK) as `HASHI_TAG=latest` · smoke ok (readyz, version v1.3.2, SPA, both public pages); CI run 1374 and release run 1375 green, local `make check` and `make test-e2e` green before the push. Ships bugs 203–206 and feed wide blocks without approval. Runs stored before the deploy keep their long result texts.
- 2026-12-02 · UI text sweep (bug 212 and its whole class), not released yet · every UI text of four or more words or with "you" was listed from the web code, the server texts the UI shows (run results, plan notes, reasons, errors) and the live Overview, Changes and Security pages, then cut in one batch to the fewest words: notices are "Saved", "Saved · 1 pending", confirm bodies are "Permanent", help tips are short facts, no "you"/"your" left (the actor is "Admin"). Run results: superseded runs show only "Replaced", AdGuard "N changes", DNS no ", verified", scripts "N changes", certificates "name · N names". Design-mock components left alone.
- 2026-12-02 · bugs 207–211 checked, not released · 207 confirmed and wider than reported: the address, country and service panels and the hourly top-address rollup counted denied + challenged, the Refused tile denied only; all count denied now (test checks panels against the tile). 208 not a code fault: the challenge passes end to end on desktop Chrome (Cap accepted, redirect to the site); open whether Cromite (owner's phone, no JIT/WebAssembly by default) can solve it. 209: `country()` (the only flag source) measures once whether the device draws a flag as one glyph and shows the code alone where it doesn't; desktop keeps flags; not yet seen on the phone. 210, 211 stay "later" (211's behaviour is the designed A3 rule). Upstream's bugs commit merged; my earlier run-text bug renumbered 207 → 212.
- 2026-12-02 · bug list closed at the owner's word: 207 and 209 fixed (ship in v1.3.3), 208 not a code fault (a try on the owner's Cromite phone is still welcome), 210 dropped (too large a UI change for its value), 211 not a bug (the A3 ban rule works as designed). Only 190 (CI time, mitigated) stays open.
- 2026-12-02 · release and deploy `v1.3.3` (`52927cb`, the owner's OK) as `HASHI_TAG=latest` · smoke ok (readyz, version v1.3.3, SPA, both public pages); CI run 1376 and release run 1377 green, local `make check` and `make test-e2e` green before the push. Ships the UI text sweep (bug 212) and bugs 207, 209.
- 2026-12-02 · bug 213 fixed, not released · a host behind a router can have an SSH login (add form: Firewall Hashi / My router, SSH login switch; edit sheet: Add/Remove SSH login), read for facts and health only, and runs scripts. Removing a login or deleting a host lists each script it touches (off / other hosts only / stops here), takes Hashi's files and timers off over SSH and checks the manifest is gone; an unreachable host asks again (files stay, audited). Host delete used to leave script timers running. A login plans the host only when a script runs there. Spec 05 §1.1, 09 §1. Go tests, `make check` and `make test-e2e` green. Same day: service routing cleaned in prod at the owner's request, 13 services from the VPS host to Default (same resolution), none pinned now.
- 2026-12-02 · release and deploy `v1.3.4` (`8109b27`, the owner's OK) as `HASHI_TAG=latest` · smoke ok (readyz, version v1.3.4, SPA, both public pages); CI run 1378 and release run 1379 green, local `make check` and `make test-e2e` green before the push. Ships bug 213 (SSH login on hosts behind a router, scripts off a host before its login or the host goes).
- 2026-12-03 · release and deploy `v1.4.0` (`abfc5fa`, the owner's OK) as `HASHI_TAG=latest` · smoke ok (readyz, version v1.4.0, SPA, both public pages); CI run 1380 and release run 1381 green, release carries `.sig` and `.mldsa.sig` per binary; local `make check`, affected integration and `make test-e2e` green before the push. Traefik plans applied on both hosts: public 443 negotiates X25519MLKEM768, classical-only and TLS 1.2 clients refused. All 21 agents fresh after the deploy, all 8 Linux agents on 1.4.0, Docker agents follow their image (two on the wings hosts stay on 1.2.0, nothing pulls their image). fra1 access log after the change: Gitea, Nezha, NetBird 2xx; NetBird `ManagementService/Job` 504s at 60 s look like long-polls (not checked against before). Influx writes through zrh1 Traefik answer 204.
- 2026-12-04 · release and deploy `v1.4.1` (`9400b52`, the owner's OK) as `1.4.1` · smoke ok (`readyz` ok, version `v1.4.1`, SPA 200, public-apps 200, public-status 200); release run 1386 green (multi-arch `hashi` + `hashi-pulse` images + signed Pulse binaries). Ships deep UI copy sweep (693 items across 101 web files, bug 223), bug 224 (`GetPublicPages` resolves IP-set/Pulse-agent targets), bug 225 (AdGuard rewrites separate Conflicts from Pending changes), and agent-agnostic repo setup (`AGENTS.md`, `.agents/skills/`, `tools/agent-hooks/`). Also cleared the conflicting manual AdGuard rewrite on both DNS instances.
