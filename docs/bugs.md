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
| 207 | function | fixed locally | Security dashboard | Confirmed: the Most refused addresses, Refused by country and Most targeted services panels (minute and hourly queries, and the hourly top-address rollup's ranking) counted denied plus challenged requests, the Refused tile denied only. All now count denied only, like the tile; the API field says so. | 2026-12-02 |
| 208 | function | unverified | Security dashboard | Not a code fault: on desktop Chrome the challenge page loads, Cap accepts the solve and the browser goes on to the site (2026-12-02). 30 days: 770 challenged, 4 solved; 0 solved in 7 days = bots. Open question: the owner's phone runs Cromite (Android 17), which turns off the JIT and with it WebAssembly by default; Cap's proof of work may fail there. Needs a try on that phone. | 2026-12-02 |
| 209 | visual | fixed locally | Everywhere a country shows (one function, `country()`) | Seen on Cromite (Android 17). The page now measures once whether the device draws a flag as one glyph; where it doesn't, only the code shows ("BE"). Desktop Chrome keeps flags (measured). The check runs once per page load, about 2 ms; Lighthouse (mobile, gzip as in prod) on the Security page: performance 80, accessibility 100, best practices 100, blocking time 10–20 ms (2026-12-02). Not yet checked on the phone. | 2026-12-02 |
| 210 | later | reported | Security dashboard | "Allowed" mixes the homelab's own service-to-service traffic with outside traffic, so 3.3M in 7d says little. Add an internal vs. external split (or a filter). | 2026-12-02 |
| 211 | later | reported | Abuse engine | Repeated unsolved challenges from the same cloud-provider range (one country dominates refused/challenged) only end in 17 bans. Consider banning an address after N unsolved challenges, or challenging its whole range harder. | 2026-12-02 |
