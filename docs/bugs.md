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
| 204 | visual | reproduced | Services → add/edit → Public traffic enters through | The default choice is labelled "The host it runs on", so a new service looks pinned to its own host. It isn't: empty means no override, the service follows its host's routing (`on.<host>`, which follows the host's "enters through" setting, 03 §5.1). The owner: shouldn't it be "follow default", with the default being what the host is routed through? The label should say that and name where it currently goes. | 2026-12-02 |
| 205 | visual | reported | Pending changes, a firewall plan that blocks a wide range | Three explaining sentences addressed to the owner instead of facts: the range "is newly blocked (block4): nothing there can reach this host or the services behind it, and this host gets no answers from it either", then "Afterwards Hashi logs in to … and checks that NetBird still reaches its management server" and "If either check fails, the host puts its previous rules back by itself after 3 minutes" (`web/src/lib/sync.ts` stakes, `internal/firewall/apply.go` TableRisk). Other notes say "your current address". It doesn't name what caused the block (which feed or set). Breaks 10c §4 (default: no text). | 2026-12-02 |
| 206 | visual | reported | Pending changes → Recent runs | Each run is a sentence: "2 changes applied on host1 and verified through the Traefik API; 1 certificate served with the expected fingerprint", "… applied on host2; table verified" (`internal/traefik/manager.go`, `internal/firewall/plan.go`), after an Applied tag that already says it worked. The owner: that's talking to me, not UI. | 2026-12-02 |
