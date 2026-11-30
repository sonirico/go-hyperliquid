---
name: hl-tests-quality
description: Use when a test of this SDK is added or changed, when a fix lands with its regression test, when a pull request claims its tests cover a change, when asked whether the tests would catch a bug, whether a test is vacuous, or for a mutation check of the websocket dispatch and of the signing helpers.
argument-hint: ""
allowed-tools: Bash(.claude/skills/hl-tests-quality/run.sh:*), Read(/tmp/*-hl-tests-quality-*)
---

**Requires `python3` and `go`.** If either is unavailable, install it with the system package manager, then retry.

## What This Skill Does

Reports every deliberate break of the code that the unit tests do not notice, and leaves a receipt of the run for the commit it applies to.

## Arguments

| Argument | Behaviour |
|---|---|
| *(none)* | Break the code one line at a time and report the breaks no test catches. |

---

## Steps

1. Run `.claude/skills/hl-tests-quality/run.sh --check` from the repository root. It takes several minutes.
  - `EXIT CODE 0:` Every break was caught. Continue to step 2.
  - `EXIT CODE 1:` Some breaks were not caught. Continue to step 2.
  - `EXIT CODE 2:` IMMEDIATELY terminate and surface the raw error.
  - `EXIT CODE 3:` The unit tests fail before any break. Read the file at the printed path, re-emit its failing lines, then terminate.

2. Read the file at the printed path and re-emit its contents verbatim.
  - *NOTE*: Each finding line is `<check>`, `<file>:<line>`, `<message>`. The `# examined` lines give the number of breaks run and the path of the receipt.
  - NEVER report "every break was caught" when the `# mutants:` line shows 0 run. Report the check as not examined.

## Notes

- **IMPORTANT NOTE: Each run leaves a receipt for the current commit.** A pull request shows it with `scripts/pr-receipt.sh`, see `AGENTS.md`.
- **CRITICAL NOTE: NEVER edit a Go file of the repository while step 1 runs.** The run rewrites source files and restores them.
- **CRITICAL NOTE: Do not self-remediate a `run.sh` failure or read its internals.** React only to the documented exit codes.
- **IMPORTANT NOTE: This skill adds no test.** NEVER fix a finding as part of running it.
- **CRITICAL NOTE: The receipt is the evidence.** NEVER state that a test catches a bug without the receipt of the commit under review.
