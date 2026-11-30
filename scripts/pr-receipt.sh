#!/usr/bin/env bash
# pr-receipt.sh - prints the receipt block a pull request carries in its description
# Usage: scripts/pr-receipt.sh
# It reads the receipts the hl-invariants, hl-tests-coverage and hl-tests-quality skills wrote
# for HEAD. Exit codes: 0=block printed  1=a receipt is missing, has findings or is of a dirty tree  2=script error

set -uo pipefail

ROOT=$(git rev-parse --show-toplevel 2>/dev/null) || { echo "not inside a git repository" >&2; exit 2; }
SHA=$(git -C "$ROOT" rev-parse HEAD)

python3 -I - "$ROOT/.claude/receipts/$SHA" "$SHA" <<'PY'
import json
import sys
from pathlib import Path

directory, sha = Path(sys.argv[1]), sys.argv[2]
skills = ["hl-invariants", "hl-tests-coverage", "hl-tests-quality"]
rows, problems = [], []
for skill in skills:
    path = directory / f"{skill}.json"
    if not path.exists():
        problems.append(f"{skill}: no receipt for {sha}, run .claude/skills/{skill}/run.sh --check")
        continue
    receipt = json.loads(path.read_text())
    if receipt["dirty"]:
        problems.append(f"{skill}: the receipt is of a tree with uncommitted changes, commit and run it again")
    if receipt["findings"]:
        problems.append(f"{skill}: {len(receipt['findings'])} findings")
    # A local path says nothing to the reader of the pull request.
    examined = [line for line in receipt["examined"] if not line.startswith("receipt:")]
    rows.append(f"| {skill} | {len(receipt['findings'])} | {'; '.join(examined)} |")
if problems:
    print("\n".join(problems), file=sys.stderr)
    sys.exit(1)
print(f"<!-- hl-receipt {sha} -->")
print("## Receipt")
print()
print(f"Skills run on `{sha}` with a clean tree.")
print()
print("| skill | findings | examined |")
print("|---|---|---|")
print("\n".join(rows))
PY
