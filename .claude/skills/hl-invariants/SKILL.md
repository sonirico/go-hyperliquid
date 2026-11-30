---
name: hl-invariants
description: Use when a change to this SDK is about to be reviewed, committed, pushed or merged, when reviewing a pull request from a contributor, when a websocket callback never fires, when a constructor or helper panics, when a README example may no longer compile, or when asked whether the repository still holds its invariants.
argument-hint: ""
allowed-tools: Bash(.claude/skills/hl-invariants/run.sh:*), Read(/tmp/*-hl-invariants-*.txt)
---

**Requires `python3` and `go`.** If either is unavailable, install it with the system package manager, then retry.

## What This Skill Does

Reports every place where the working tree breaks an invariant this repository has already shipped a bug for. It changes no tracked file.

## Arguments

| Argument | Behaviour |
|---|---|
| *(none)* | Check the working tree and report the findings. |

---

## Steps

1. Run `.claude/skills/hl-invariants/run.sh --check` from the repository root.
  - `EXIT CODE 0:` No findings. Continue to step 2.
  - `EXIT CODE 1:` Findings exist. Continue to step 2.
  - `EXIT CODE 2:` IMMEDIATELY terminate and surface the raw error.

2. Read the file at the printed path and re-emit its contents verbatim.
  - *NOTE*: Each finding line is `<check>`, `<file>:<line>`, `<message>`. The `# examined` lines say what each check looked at.
  - NEVER report "no findings" for a check whose `# examined` line shows a count of 0. Report that check as not examined.

## Notes

- **IMPORTANT NOTE: Each run leaves a receipt for the current commit.** A pull request shows it with `scripts/pr-receipt.sh`, see `AGENTS.md`.
- **IMPORTANT NOTE: This skill changes no tracked file.** NEVER fix a finding as part of running it.
- **CRITICAL NOTE: Do not self-remediate a `run.sh` failure or read its internals.** React only to the documented exit codes.
- **CRITICAL NOTE: A finding is NEVER dismissed as already known.** Every line of the report is re-emitted.
