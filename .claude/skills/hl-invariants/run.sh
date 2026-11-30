#!/usr/bin/env bash
# run.sh - driver for the hl-invariants skill
# Usage:
#   run.sh --check    run every check on the working tree; writes the receipt of the commit; prints the report path
# Exit codes: 0=no findings  1=findings listed in the report  2=script error

set -uo pipefail

die() { echo "==> ERROR: $*" >&2; exit 2; }
log() { echo "==> $*" >&2; }

SKILL_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
ROOT=$(git rev-parse --show-toplevel 2>/dev/null) || die "not inside a git repository"
PROJECT=$(basename "$ROOT")
BRANCH_SLUG=$(git -C "$ROOT" branch --show-current | sed 's|/|-|g')
REPORT="/tmp/${PROJECT}-hl-invariants-${BRANCH_SLUG:-detached}.txt"

case "${1:-}" in

--check)
  command -v python3 >/dev/null || die "python3 not found"
  command -v go >/dev/null || die "go not found"
  log "checking $ROOT"
  python3 -I "$SKILL_DIR/checks.py" "$ROOT" > "$REPORT"
  status=$?
  [ "$status" -le 1 ] || die "the checks did not run to the end"
  python3 -I "$SKILL_DIR/receipt.py" "$ROOT" hl-invariants "$REPORT" "$status" || die "the receipt was not written"
  echo "$REPORT"
  exit "$status"
  ;;

*)
  echo "usage: run.sh --check" >&2
  exit 1
  ;;

esac
