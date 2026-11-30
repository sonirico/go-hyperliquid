#!/usr/bin/env bash
# run.sh - driver for the hl-pr-intake skill
# Usage:
#   run.sh --check <pr>    check state, title, overlap, removed exported declarations and changed tests; prints the report path. Runs no code of the pull request
#   run.sh --prove <pr>    run the tests of the pull request with and without its code change; prints the report path
# Exit codes: 0=no findings  1=findings listed in the report  2=script error

set -uo pipefail

die() { echo "==> ERROR: $*" >&2; exit 2; }
log() { echo "==> $*" >&2; }

SKILL_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
ROOT=$(git rev-parse --show-toplevel 2>/dev/null) || die "not inside a git repository"
PROJECT=$(basename "$ROOT")
VERB="${1:-}"
PR="${2:-}"
STEM="/tmp/${PROJECT}-hl-pr-intake-${PR}"

intake() {
  [[ "$PR" =~ ^[0-9]+$ ]] || die "the pull request number is required"
  command -v python3 >/dev/null || die "python3 not found"
  command -v gh >/dev/null || die "gh not found"
  command -v go >/dev/null || die "go not found"
  python3 -I "$SKILL_DIR/intake.py" "$1" "$ROOT" "$PR" "$2" > "$3"
  local status=$?
  [ "$status" -le 1 ] || die "the intake did not run to the end"
  echo "$3"
  exit "$status"
}

case "$VERB" in

--check)
  log "checking pull request $PR"
  intake check "${STEM}.diff" "${STEM}-check.txt"
  ;;

--prove)
  log "running the tests of pull request $PR with and without its change"
  intake prove "${STEM}-worktree" "${STEM}-prove.txt"
  ;;

*)
  echo "usage: run.sh --check <pr> | --prove <pr>" >&2
  exit 1
  ;;

esac
