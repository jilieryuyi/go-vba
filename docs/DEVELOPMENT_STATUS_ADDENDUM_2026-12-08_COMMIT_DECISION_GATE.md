# Development Status Addendum — Mutation Batch Commit Decision Gate (2026-12-08)

## Implemented

Added `RecordCommitDecision` to the prepared-batch recovery coordinator. It performs a read-only cross-store audit first and permits the irreversible `Prepared -> CommitDecided` transition only when the immutable manifest exists and every listed mutation has a durable `Applied` receipt. The final transition uses the registry's compare-and-transition operation as its concurrency gate.

The batch audit now treats incomplete receipts as inconsistent not only for `Committed`, but also for `CommitDecided` and `Unknown` with `CommitDecisionRecorded=true`. These states all represent an irreversible commit decision and must not coexist with an incomplete pre-commit mutation batch.

## Regression coverage

- Commit decision is rejected before a manifest/batch exists.
- A fully Applied two-mutation batch can be advanced to CommitDecided.
- CommitDecided with a missing receipt is reported as inconsistent.

## Commits

- `6fb2a451b35e2cd9d98b16818670005af61bbbab` — extend audit invariant to irreversible decision states.
- `c15eee4a2ff448801f76ae74e084cac033da2c13` — add commit decision gate.
- `c079205006b48ff5c314fbea667b30c55d4f8448` — add regression tests.

## Validation

No local Go compiler/test execution was performed. Check GitHub Actions for actual runner execution; runner allocation failures do not validate compilation or tests.
