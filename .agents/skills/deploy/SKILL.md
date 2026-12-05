---
name: deploy
description: Deploy a Hashi release image to the production Docker host and record it in progress.md.
argument-hint: "[image tag, default: latest]"
---

Deploy when the user asks to deploy (if the user already asked to deploy in their prompt, proceed directly without asking for confirmation again; never deploy unasked).

1. Confirm the commit is pushed and the release workflow for the target tag (`${ARGUMENTS:-latest}`) is green (remember: `release.yml` gates publishing on full CI passing, and injects `pulse.ReleaseTag` automatically from the `v*` tag — no manual `chore(release)` commit needed).
2. Run `make deploy ENV=prod TAG=<tag>` (uses `deploy/targets/prod.env`; master key and `.env` stay on the host).
3. `deploy.sh` waits for `/readyz` and runs smoke checks automatically.
4. On failure: run `make rollback ENV=prod`, then use the `debug` skill.
5. Append date, tag, and result to `docs/progress.md`.
