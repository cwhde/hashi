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
| 207 | function | reported | Security dashboard | The Refused tile (864 in 7d) is smaller than the top single address in "Most refused addresses" (1,706) and than one country in "Refused by country" (27k). The country panel's total is close to Challenged, not Refused, so it probably counts challenged requests too, or the panels use different windows. | 2026-12-02 |
| 208 | function | reported | Security dashboard | Challenges panel: 126 challenged, 0 solved, 109 not solved yet, 17 banned over the window. Probably all bots, but check that a real browser can still pass a challenge end to end. | 2026-12-02 |
| 209 | visual | reported | Security dashboard | Country flags in "Refused by country" show as boxed letters on Android Chrome (no flag emoji font). Use SVG flags or the plain code. | 2026-12-02 |
| 210 | later | reported | Security dashboard | "Allowed" mixes the homelab's own service-to-service traffic with outside traffic, so 3.3M in 7d says little. Add an internal vs. external split (or a filter). | 2026-12-02 |
| 211 | later | reported | Abuse engine | Repeated unsolved challenges from the same cloud-provider range (one country dominates refused/challenged) only end in 17 bans. Consider banning an address after N unsolved challenges, or challenging its whole range harder. | 2026-12-02 |
| 212 | visual | reproduced | Pending changes → Recent runs | A superseded run reads "Replaced: replaced by a newer plan" next to its superseded tag (should be nothing); AdGuard runs read "1 rewrites changed". Same as 206: the result repeats the tag or isn't a short fact. | 2026-12-02 |
