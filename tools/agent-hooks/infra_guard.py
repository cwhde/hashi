#!/usr/bin/env python3
"""PreToolUse(Bash) hook: force human confirmation for destructive/mutating commands on remote hosts.

Read-only inspection over SSH (including `pct exec <id> -- docker ps/logs/cat/...`) runs freely.
Compound commands are split on top-level shell separators (&&, ||, ;, newline) so a local command
like `rm -rf /tmp/foo && ssh host 'hostname'` is not misclassified as a remote mutation.
"""
import json
import re
import sys

REMOTE = re.compile(r"\b(ssh|scp|rsync|sftp|pct|qm|pvesh)\b")
MUTATING = [
    r"\biptables(-restore)?\b(?!.*(?:\s-(?:L|S|-list)\b|-save\b))",
    r"\bip6?tables\s+-(F|X|D|I|A|P|R|N|Z)\b",
    r"\bipset\s+(flush|destroy|del|add|swap|restore|create)\b",
    r"\bnft\s+(flush|delete|add|insert|replace|-f)\b",
    r"\bnetfilter-persistent\s+(save|flush|reload)\b",
    r"\bsystemctl\s+(restart|stop|start|disable|enable|reload|mask|daemon-reload)\b",
    r"\brc-service\b.*\b(restart|stop|start)\b",
    r"\b(reboot|shutdown|poweroff|halt)\b",
    # Note: `pct exec` is intentionally excluded here so read-only commands inside an LXC
    # (`pct exec 106 -- docker ps`, `docker logs`, `cat`, ...) run freely; mutating commands
    # executed via `pct exec` are caught by the other patterns in this list.
    r"\bpct\s+(stop|destroy|set|reboot|restore|start|create)\b",
    r"\bqm\s+(stop|destroy|set|reboot|restore|start|create)\b",
    r"\bdocker(\s+compose)?\s+.*\b(up|down|rm|stop|restart|kill|pull|prune)\b",
    r"\bnetbird\s+(down|up|service|routes)\b",
    r"\brm\s+-[a-zA-Z]*r",
    r"\b(apt|apt-get|apk|dnf)\s+(install|remove|purge|upgrade|add|del)\b",
    r"(>|tee\s)\s*/etc/",
    r"\bsed\s+-i\b",
    r"\bcurl\b.*-X\s*(POST|PUT|PATCH|DELETE)",
]


def split_top_level(command):
    """Split a shell command on unquoted &&, ||, ;, or newline."""
    segments = []
    buf = []
    quote = None
    escaped = False
    i = 0
    n = len(command)
    while i < n:
        ch = command[i]
        if escaped:
            buf.append(ch)
            escaped = False
            i += 1
            continue
        if ch == "\\" and quote != "'":
            buf.append(ch)
            escaped = True
            i += 1
            continue
        if quote:
            buf.append(ch)
            if ch == quote:
                quote = None
            i += 1
            continue
        if ch in ("'", '"'):
            quote = ch
            buf.append(ch)
            i += 1
            continue
        if ch in (";", "\n"):
            seg = "".join(buf).strip()
            if seg:
                segments.append(seg)
            buf = []
            i += 1
            continue
        if command[i:i + 2] in ("&&", "||"):
            seg = "".join(buf).strip()
            if seg:
                segments.append(seg)
            buf = []
            i += 2
            continue
        buf.append(ch)
        i += 1
    seg = "".join(buf).strip()
    if seg:
        segments.append(seg)
    return segments


def is_antigravity(data):
    return isinstance(data, dict) and ("toolCall" in data or "conversationId" in data)


def extract_command(data):
    if is_antigravity(data):
        args = data.get("toolCall", {}).get("args", {})
        return args.get("CommandLine", "") or args.get("command", "")
    return data.get("tool_input", {}).get("command", "")


def emit_ask(agy, reason):
    if agy:
        print(json.dumps({"decision": "force_ask", "reason": reason}))
    else:
        print(json.dumps({
            "hookSpecificOutput": {
                "hookEventName": "PreToolUse",
                "permissionDecision": "ask",
                "permissionDecisionReason": reason,
            }
        }))


def check_command(command):
    """Return matched mutation pattern if any remote segment contains a mutating operation, else None."""
    for seg in split_top_level(command):
        if not REMOTE.search(seg):
            continue
        for pat in MUTATING:
            if re.search(pat, seg):
                return pat
    return None


def main():
    data = json.load(sys.stdin)
    agy = is_antigravity(data)
    command = extract_command(data)
    matched = check_command(command)
    if matched:
        emit_ask(
            agy,
            "Remote state change (matched %s). Production infrastructure: confirm this exact command." % matched,
        )
        return 0
    if agy:
        print("{}")
    return 0


if __name__ == "__main__":
    try:
        sys.exit(main())
    except Exception:
        print(json.dumps({"hookSpecificOutput": {"hookEventName": "PreToolUse", "permissionDecision": "ask",
                                                 "permissionDecisionReason": "infra_guard error; confirm manually."}}))
        sys.exit(0)
