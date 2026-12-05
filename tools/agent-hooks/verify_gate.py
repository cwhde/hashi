#!/usr/bin/env python3
"""Stop hook: run fast, scoped checks ONLY for dirty code files when a turn finishes.

Never runs the full Go -race suite on turn end; CI runs full -race before any release.
Loop guard: after MAX_BLOCKS consecutive failed checks in one session, let the agent stop
and tell it to record the failure under "Blocked" in docs/progress.md.
"""
import json
import os
import signal
import subprocess
import sys

PROJECT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.realpath(__file__))))
MAX_BLOCKS = 2
TIMEOUT_S = 120

IGNORED_PREFIXES = (
    "docs/",
    ".claude/",
    ".agents/",
    ".unslop-ui/",
    "web/node_modules/",
    "web/.svelte-kit/",
    "web/test-results/",
    "web/playwright-report/",
)
IGNORED_EXACT = {
    "web/e2e/.hashi.log",
    "web/e2e/.state.json",
    "web/e2e/.seed-state.json",
}
LINT_EXTS = (".js", ".ts", ".mjs", ".cjs", ".svelte")


def build_env():
    env = os.environ.copy()
    extra = ["/usr/local/go/bin", os.path.expanduser("~/.local/bin")]
    cur = env.get("PATH", "").split(os.pathsep) if env.get("PATH") else []
    prepend = [p for p in extra if os.path.isdir(p) and p not in cur]
    if prepend:
        env["PATH"] = os.pathsep.join(prepend + cur)
    return env


def dirty_paths(project):
    """Return sorted relative paths of modified/untracked files from git status."""
    try:
        out = subprocess.run(
            ["git", "status", "--porcelain", "-uall", "-z"],
            cwd=project,
            capture_output=True,
            timeout=20,
        ).stdout
    except Exception:
        return []
    paths = []
    entries = out.split(b"\0")
    i = 0
    while i < len(entries):
        raw = entries[i]
        i += 1
        if len(raw) < 4:
            continue
        status = raw[:2].decode("utf-8", errors="replace")
        path = raw[3:].decode("utf-8", errors="replace")
        # Renamed/copied entries emit an extra NUL-terminated original path next.
        if status[0] in ("R", "C") or status[1] in ("R", "C"):
            i += 1
        if path.endswith(".md") or path in IGNORED_EXACT or path.startswith(IGNORED_PREFIXES):
            continue
        paths.append(path)
    return sorted(set(paths))


def run_cmd(cmd, cwd, env, timeout=TIMEOUT_S):
    proc = subprocess.Popen(
        cmd,
        cwd=cwd,
        env=env,
        stdout=subprocess.PIPE,
        stderr=subprocess.STDOUT,
        text=True,
        start_new_session=True,
    )
    try:
        out, _ = proc.communicate(timeout=timeout)
        return proc.returncode == 0, out or ""
    except subprocess.TimeoutExpired:
        os.killpg(proc.pid, signal.SIGKILL)
        proc.communicate()
        return False, "command timed out after %ss: %s" % (timeout, " ".join(cmd))


def existing(project, paths):
    return [p for p in paths if os.path.isfile(os.path.join(project, p))]


def run_scoped_checks(project, paths):
    env = build_env()
    go_files = [p for p in paths if p.endswith(".go")]
    go_mod = any(p in ("go.mod", "go.sum", "tools/go.mod", "tools/go.sum") for p in paths)
    web_files = [p for p in paths if p.startswith("web/")]
    py_files = existing(project, [p for p in paths if p.endswith(".py")])
    deploy_changed = any(p.startswith("deploy/") for p in paths)

    steps = []

    # 1. Python syntax checks (instant)
    if py_files:
        steps.append(("python syntax", ["python3", "-m", "py_compile", *py_files], project))

    # 2. Go formatting + cached non-race unit tests ONLY for changed packages
    existing_go = existing(project, go_files)
    if existing_go:
        steps.append(("gofmt", ["sh", "-c", 'out="$(gofmt -l "$@")"; [ -z "$out" ] || { echo "gofmt needed:"; echo "$out"; exit 1; }', "_", *existing_go], project))
    if go_mod:
        steps.append(("go test ./...", ["go", "test", "./..."], project))
    elif go_files:
        pkg_dirs = sorted({
            ("./" + os.path.dirname(p)) if os.path.dirname(p) else "."
            for p in go_files
            if os.path.isdir(os.path.join(project, os.path.dirname(p)))
        })
        # Filter to dirs that still have at least one .go file
        pkg_dirs = [
            d for d in pkg_dirs
            if any(f.endswith(".go") for f in os.listdir(os.path.join(project, d)))
        ]
        if pkg_dirs:
            steps.append(("go test (changed)", ["go", "test", *pkg_dirs], project))

    # 3. Deploy script bookkeeping test if deploy/ changed
    if deploy_changed and os.path.isfile(os.path.join(project, "deploy/test/rollback_test.sh")):
        steps.append(("deploy-test", ["deploy/test/rollback_test.sh"], project))

    # 4. Web formatting, lint, and (when web/src/ changed) typecheck + unit tests
    if web_files and os.path.isdir(os.path.join(project, "web/node_modules")):
        web_dir = os.path.join(project, "web")
        rel_web = [p[len("web/"):] for p in existing(project, web_files)]
        prettier_targets = [
            p for p in rel_web
            if not p.startswith("static/") and p not in ("src/lib/api/schema.gen.ts", "src/lib/styles/shadcn-svelte.css", "pnpm-lock.yaml")
        ]
        if prettier_targets:
            steps.append(("prettier (changed)", ["pnpm", "exec", "prettier", "--check", "--ignore-unknown", *prettier_targets], web_dir))
        eslint_targets = [
            p for p in rel_web
            if p.endswith(LINT_EXTS) and p != "src/lib/api/schema.gen.ts" and not p.startswith("scripts/testdata/")
        ]
        if eslint_targets:
            steps.append(("eslint (changed)", ["pnpm", "exec", "eslint", *eslint_targets], web_dir))
        src_changed = any(
            p.startswith("web/src/") or p in ("web/package.json", "web/tsconfig.json", "web/svelte.config.js")
            for p in web_files
        )
        if src_changed:
            steps.append(("svelte-check", ["pnpm", "run", "--silent", "check"], web_dir))
            steps.append(("vitest", ["pnpm", "run", "--silent", "test"], web_dir))

    for label, cmd, cwd in steps:
        ok, out = run_cmd(cmd, cwd, env)
        if not ok:
            return False, f"[{label}] failed:\n{out}"
    return True, ""


def main():
    data = json.load(sys.stdin)
    agy = isinstance(data, dict) and ("conversationId" in data or "terminationReason" in data)
    project = PROJECT

    if agy and data.get("terminationReason") and data.get("terminationReason") != "NO_TOOL_CALL":
        print("{}")
        return 0

    paths = dirty_paths(project)
    if not paths:
        if agy:
            print("{}")
        return 0

    state_dir = os.path.join(project, ".agents", ".state")
    os.makedirs(state_dir, exist_ok=True)
    session_key = data.get("conversationId") or data.get("session_id") or "default"
    state = os.path.join(state_dir, "verify-blocks-%s" % session_key)
    blocks = int(open(state).read().strip() or 0) if os.path.exists(state) else 0

    ok, output = run_scoped_checks(project, paths)

    if ok:
        if os.path.exists(state):
            os.remove(state)
        if agy:
            print("{}")
        return 0

    if blocks >= MAX_BLOCKS:
        os.remove(state)
        msg = (
            "Scoped checks still fail after %d attempts. Stop fixing. Write the failing output, your "
            "hypothesis and what you tried under 'Blocked' in docs/progress.md, then tell the user." % MAX_BLOCKS
        )
        if agy:
            print("{}")
            return 0
        print(msg, file=sys.stderr)
        return 0

    with open(state, "w") as f:
        f.write(str(blocks + 1))
    tail = "\n".join(output.strip().splitlines()[-40:])
    msg = (
        "Scoped check failed (attempt %d/%d):\n%s\n\nFix the cause. Do not weaken, skip or delete tests, "
        "and do not edit TestInvariant_* tests." % (blocks + 1, MAX_BLOCKS, tail)
    )
    if agy:
        print(json.dumps({"decision": "continue", "reason": msg}))
        return 0
    print(msg, file=sys.stderr)
    return 2


if __name__ == "__main__":
    try:
        sys.exit(main())
    except Exception:
        sys.exit(0)  # a broken hook must never wedge the session
