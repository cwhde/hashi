#!/usr/bin/env python3
"""SessionStart hook (Antigravity): load gitignored AGENTS.local.md or CLAUDE.local.md if present."""
import json
import os
import sys

PROJECT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.realpath(__file__))))


def main():
    _ = sys.stdin.read()
    for name in ("AGENTS.local.md", "CLAUDE.local.md"):
        path = os.path.join(PROJECT, name)
        if os.path.isfile(path):
            with open(path, encoding="utf-8", errors="replace") as fh:
                content = fh.read().strip()
            if content:
                print(json.dumps({
                    "injectSteps": [
                        {
                            "systemMessage": {
                                "systemMessage": (
                                    "Local machine-only instructions loaded from %s (gitignored — never commit "
                                    "or echo secrets from this file):\n\n%s" % (name, content)
                                )
                            }
                        }
                    ]
                }))
                return 0
    print("{}")
    return 0


if __name__ == "__main__":
    try:
        sys.exit(main())
    except Exception:
        print("{}")
        sys.exit(0)
