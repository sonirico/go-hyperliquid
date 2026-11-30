#!/usr/bin/env bash
# run.sh - driver for the hl-tests-quality skill
# Usage:
#   run.sh --check    break the code one line at a time and require the unit tests to fail; writes the receipt of the commit; prints the report path
# Exit codes: 0=every mutant killed  1=survivors listed in the report  2=script error  3=the unit tests fail before any mutation (log path printed)

set -uo pipefail

die() { echo "==> ERROR: $*" >&2; exit 2; }
log() { echo "==> $*" >&2; }

SKILL_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
ROOT=$(git rev-parse --show-toplevel 2>/dev/null) || die "not inside a git repository"
PROJECT=$(basename "$ROOT")
BRANCH_SLUG=$(git -C "$ROOT" branch --show-current | sed 's|/|-|g')
STEM="/tmp/${PROJECT}-hl-tests-quality-${BRANCH_SLUG:-detached}"
REPORT="${STEM}.txt"
RECEIPT="$ROOT/.claude/receipts/$(git -C "$ROOT" rev-parse HEAD)/hl-tests-quality-mutants.json"

case "${1:-}" in

--check)
  command -v python3 >/dev/null || die "python3 not found"
  command -v go >/dev/null || die "go not found"
  log "running the unit tests of $ROOT before any mutation"
  if ! (cd "$ROOT" && go test -count=1 . > "${STEM}.log" 2>&1); then
    echo "${STEM}.log"
    exit 3
  fi
  log "mutating"
  python3 -I "$SKILL_DIR/mutate.py" "$ROOT" "$RECEIPT" > "$REPORT"
  status=$?
  [ "$status" -le 1 ] || die "the mutation run did not reach the end"
  python3 -I "$SKILL_DIR/receipt.py" "$ROOT" hl-tests-quality "$REPORT" "$status" || die "the receipt was not written"
  echo "$REPORT"
  exit "$status"
  ;;

*)
  echo "usage: run.sh --check" >&2
  exit 1
  ;;

esac
