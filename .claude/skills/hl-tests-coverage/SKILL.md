---
name: hl-tests-coverage
description: Use when a change to this SDK adds or touches an exported function, an Exchange action, an Info request or a websocket subscription, when reviewing a pull request from a contributor, when asked which public functions have no test, which actions have no golden vector, or how much of the public API the unit tests reach.
argument-hint: ""
allowed-tools: Bash(.claude/skills/hl-tests-coverage/run.sh:*), Read(/tmp/*-hl-tests-coverage-*)
---

**Requires `python3` and `go`.** If either is unavailable, install it with the system package manager, then retry.

## What This Skill Does

Reports every exported function the unit tests never run and every Exchange action without a golden vector. It changes no tracked file.

## Arguments

| Argument | Behaviour |
|---|---|
| *(none)* | Run the unit tests with coverage and report the untested public surface. |

---

## Steps

1. Run `.claude/skills/hl-tests-coverage/run.sh --check` from the repository root.
  - `EXIT CODE 0:` No findings. Continue to step 2.
  - `EXIT CODE 1:` Findings exist. Continue to step 2.
  - `EXIT CODE 2:` IMMEDIATELY terminate and surface the raw error.
  - `EXIT CODE 3:` The unit tests fail. Read the file at the printed path, re-emit its failing lines, then terminate.

2. Read the file at the printed path and re-emit its contents verbatim.
  - *NOTE*: Each finding line is `<check>`, `<file>:<line>`, `<message>`. The `# examined` lines say what each check looked at.
  - NEVER report "no findings" for a check whose `# examined` line shows a count of 0. Report that check as not examined.

## Notes

- **IMPORTANT NOTE: Each run leaves a receipt for the current commit.** A pull request shows it with `scripts/pr-receipt.sh`, see `AGENTS.md`.
- **IMPORTANT NOTE: This skill changes no tracked file.** NEVER add a test as part of running it.
- **CRITICAL NOTE: Do not self-remediate a `run.sh` failure or read its internals.** React only to the documented exit codes.
- **CRITICAL NOTE: A covered function is NOT a tested function.** NEVER present an empty report as proof that the tests would catch a bug.
