"""Select CI jobs and Go test paths from the exact diff for both PRs and main pushes."""

import json
import os
import re
import subprocess

JOBS = ("go", "web", "web_gen", "integration", "e2e")
ZERO_SHA = "0" * 40

# Files that never affect runtime behavior, builds, or tests.
IGNORED_EXACT = {
    "README.md",
    "CLAUDE.md",
    "AGENTS.md",
    "LICENSE",
    ".gitignore",
}
IGNORED_PREFIXES = (
    "docs/",
    ".claude/",
    ".agents/",
    ".unslop-ui/",
    "tools/agent-hooks/",
)

# Packages that have //go:build integration tests (or are core deps of them).
INTEGRATION_PREFIXES = (
    "internal/adguard/",
    "internal/certs/",
    "internal/edge/",
    "internal/firewall/",
    "internal/geoip/",
    "internal/itest/",
    "internal/pulse/",
    "internal/scripts/",
    "internal/secrets/",
    "internal/sshx/",
    "internal/store/",
    "internal/traefik/",
    "internal/vault/",
    "agents/pulse/",
)

# Non-test Go trees that back the HTTP API / SPA / setup flow exercised by Playwright E2E.
E2E_GO_PREFIXES = (
    "cmd/hashi/",
    "internal/app/",
    "internal/auth/",
    "internal/httpapi/",
    "internal/setup/",
    "internal/web/",
)

# Inputs that require regenerating sqlc / OpenAPI / scopes code.
GEN_EXACT = {
    "api/openapi.yaml",
    "sqlc.yaml",
}
GEN_PREFIXES = (
    "internal/store/migrations/",
    "internal/store/queries/",
    "internal/httpapi/gen/",
    "internal/httpapi/scopegen/",
)


def is_ignored(path):
    return (
        path in IGNORED_EXACT
        or path.endswith(".md")
        or path.startswith(IGNORED_PREFIXES)
    )


def checks(paths):
    if not paths:
        return set(), []

    jobs = set()
    go_paths = []
    full_go = False

    for path in paths:
        if is_ignored(path):
            continue

        # Codegen inputs: need Go, Web, generate-check, and E2E (plus integration if DB schema/queries changed).
        if path in GEN_EXACT or path.startswith(GEN_PREFIXES):
            jobs.update(("go", "web", "web_gen", "e2e"))
            if path.startswith(("internal/store/migrations/", "internal/store/queries/")):
                jobs.add("integration")
            full_go = True
            continue

        # Playwright E2E & config: lint/check web + run E2E (no Go, no generate-check, no integration).
        if path.startswith("web/e2e/") or path.startswith("web/playwright.config"):
            jobs.update(("web", "e2e"))
            continue

        # Frontend source & tooling: web checks + E2E (no Go, no generate-check, no integration).
        if path.startswith("web/"):
            jobs.update(("web", "e2e"))
            continue

        # Go packages (code or embedded data/templates).
        if path.startswith(("internal/", "cmd/", "agents/")):
            jobs.add("go")
            is_test = path.endswith("_test.go")
            if path.endswith(".go"):
                go_paths.append(path)
            else:
                full_go = True
            if path.startswith(INTEGRATION_PREFIXES):
                jobs.add("integration")
            if not is_test and path.startswith(E2E_GO_PREFIXES):
                jobs.add("e2e")
            if not is_test and path.startswith(("internal/store/", "internal/httpapi/")):
                jobs.update(("web", "web_gen"))
            continue

        # Shared inputs, build/workflow/dependency/deploy/testdata changes: run everything.
        return set(JOBS), []

    if full_go:
        go_paths = []
    return jobs, sorted(set(go_paths))


def git_has_commit(sha):
    return (
        subprocess.run(["git", "cat-file", "-e", sha + "^{commit}"], capture_output=True).returncode
        == 0
    )


def resolve_base(event, pr_base, push_before):
    if event == "pull_request":
        base = pr_base
    elif event == "push":
        if push_before and push_before != ZERO_SHA:
            base = push_before
        else:
            # New branch or missing before SHA: try HEAD~1 if present.
            res = subprocess.run(["git", "rev-parse", "--verify", "-q", "HEAD~1"], capture_output=True, text=True)
            base = res.stdout.strip() if res.returncode == 0 else ""
    else:
        return ""

    if not re.fullmatch(r"[0-9a-f]{40}", base or ""):
        raise ValueError(f"missing/invalid base SHA ({base!r})")
    if not git_has_commit(base):
        subprocess.run(
            ["git", "fetch", "--no-tags", "--depth=1", "--filter=blob:none", "origin", base],
            check=True,
        )
    return base


def changed_paths(base):
    result = subprocess.check_output(["git", "diff", "--no-renames", "--name-only", "-z", base, "HEAD"])
    if len(result) > 16_000:
        raise ValueError("diff too large to pass through job outputs")
    return [p for p in os.fsdecode(result).split("\0") if p]


def main():
    event = os.environ.get("EVENT", "")
    force_full = os.environ.get("FORCE_FULL", "").lower() == "true"

    jobs, go_paths = set(JOBS), []
    if not force_full and event in ("pull_request", "push"):
        try:
            base = resolve_base(
                event,
                os.environ.get("BASE_SHA", ""),
                os.environ.get("BEFORE_SHA", ""),
            )
            paths = changed_paths(base)
            print(f"Changed files ({len(paths)}): {paths[:20]}")
            jobs, go_paths = checks(paths)
        except (subprocess.CalledProcessError, ValueError) as error:
            print(f"Cannot classify diff ({error}); running full suite.")

    outputs = {job: str(job in jobs).lower() for job in JOBS}
    outputs["go_paths"] = json.dumps(go_paths)
    with open(os.environ["GITHUB_OUTPUT"], "a", encoding="utf-8") as file:
        for key, value in outputs.items():
            print(f"{key}={value}", file=file)
            print(f"{key}={value}")


if __name__ == "__main__":
    main()
