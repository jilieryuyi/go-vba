# 2026-12-07 — Record commit decision on recovered Committed state

## Defect

The registry already allowed `Unknown -> Committed` when the adapter had proof of publication. However, it only set `CommitDecisionRecorded` when the next state was `CommitDecided`. A recovery that went directly from Unknown to Committed could therefore produce a terminal record that contradicted the idempotent Begin contract, which requires Committed to carry the decision marker.

## Change

- `CompareAndTransition` now sets `CommitDecisionRecorded` whenever the next state is either `CommitDecided` or `Committed`.
- The marker remains monotonic and continues to block `Aborted` after a commit decision.
- Added a regression test for `Prepared -> Unknown -> Committed`, including the recovered result token and the mandatory decision marker.

## Verification

- Runtime and regression test committed to `main`.
- No Go test execution is claimed; verify an allocated CI runner and actual test steps before treating this change as validated.
