#!/usr/bin/env python3
"""Writes the receipt of one run of this skill.

Usage: receipt.py <repo root> <skill> <report path> <exit status>
The receipt is .claude/receipts/<HEAD sha>/<skill>.json. It records whether the working tree
had uncommitted changes, because a receipt of a dirty tree does not describe the commit.
"""
import json
import subprocess
import sys
from pathlib import Path


def git(root, *args):
    return subprocess.run(["git", *args], cwd=root, capture_output=True, text=True, check=True).stdout.strip()


def main():
    if len(sys.argv) != 5:
        print(__doc__, file=sys.stderr)
        return 2
    root, skill, report, status = Path(sys.argv[1]), sys.argv[2], Path(sys.argv[3]), int(sys.argv[4])
    lines = report.read_text().splitlines()
    sha = git(root, "rev-parse", "HEAD")
    receipt = {
        "skill": skill,
        "sha": sha,
        "dirty": bool(git(root, "status", "--porcelain", "--untracked-files=no")),
        "exit_code": status,
        "findings": [l for l in lines if l and not l.startswith("#")],
        "examined": [l[2:] for l in lines[lines.index("# examined") + 1:]],
    }
    out = root / ".claude" / "receipts" / sha / f"{skill}.json"
    out.parent.mkdir(parents=True, exist_ok=True)
    out.write_text(json.dumps(receipt, indent=2) + "\n")
    return 0


if __name__ == "__main__":
    sys.exit(main())
