#!/usr/bin/env python3
"""PreToolUse hook (Antigravity): mirror .claude/settings.json permissions.deny and permissions.ask.

- Denies read_file on .env, .env.*, .contracts-raw/**, *.key, master.key (except .env.example).
- Forces human confirmation (force_ask) on run_command for git push --force/-f, git reset --hard,
  make deploy, and make rollback.
"""
import json
import os
import re
import sys

PROJECT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.realpath(__file__))))

ASK_COMMAND_PATTERNS = [
    (r"\bgit\s+push\b[^\n]*(\s--force\b|\s-f\b|--force-with-lease)", "Force push requires explicit confirmation."),
    (r"\bgit\s+reset\s+--hard\b", "git reset --hard requires explicit confirmation."),
    (r"\bmake\s+deploy\b", "make deploy requires explicit confirmation."),
    (r"\bmake\s+rollback\b", "make rollback requires explicit confirmation."),
]


def is_denied_path(raw_path):
    if not raw_path:
        return False
    norm = os.path.normpath(os.path.abspath(raw_path))
    try:
        rel = os.path.relpath(norm, PROJECT).replace("\\", "/")
    except ValueError:
        rel = norm.replace("\\", "/")
    base = os.path.basename(norm)
    if base == ".env.example":
        return False
    if base == ".env" or base.startswith(".env."):
        return True
    if base == "master.key" or base.endswith(".key"):
        return True
    if rel == ".contracts-raw" or rel.startswith(".contracts-raw/") or "/.contracts-raw/" in ("/" + rel):
        return True
    return False


def main():
    data = json.load(sys.stdin)
    tool = data.get("toolCall", {})
    name = tool.get("name", "")
    args = tool.get("args", {})

    if name == "read_file":
        path = args.get("Path", "") or args.get("path", "")
        if is_denied_path(path):
            print(json.dumps({
                "decision": "deny",
                "reason": "Reading secret/raw-contract file '%s' is denied by repo policy." % os.path.basename(path),
            }))
            return 0

    if name == "run_command":
        cmd = args.get("CommandLine", "") or args.get("command", "")
        for pat, reason in ASK_COMMAND_PATTERNS:
            if re.search(pat, cmd):
                print(json.dumps({"decision": "force_ask", "reason": reason}))
                return 0

    print("{}")
    return 0


if __name__ == "__main__":
    try:
        sys.exit(main())
    except Exception as e:
        print(json.dumps({"decision": "force_ask", "reason": "permission_guard error (%s); confirm manually." % e}))
        sys.exit(0)
