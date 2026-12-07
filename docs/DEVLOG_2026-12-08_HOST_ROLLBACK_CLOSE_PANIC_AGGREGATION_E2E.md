# 2026-12-08 — Host Rollback and Close panic aggregation at public invocation

## Regression

Added `TestHostTransactionRollbackAndClosePanicsAggregateAtPublicBoundary` to `internal/interpreter/host_procedure_transaction_outcome_test.go`.

A public VBA procedure stages a ByRef mutation and then raises an unhandled VBA error. During transaction finalization, the Host adapter panics in both Rollback and Close.

The test asserts that the public invocation preserves all three independent causes:

- The primary VBA `ErrUnknownIdentifier`.
- The adapter Rollback panic cause.
- The adapter Close panic cause.

It also checks structured `HostArgumentTransactionOutcome` data, the `rollback-failed` terminal state, no Commit attempt, and exactly one Rollback and Close attempt. The simulated Host value remains unchanged.

Expected lifecycle: Begin=1, Commit=0, Rollback=1, Close=1.

## Why this matters

The error path crosses two semantic domains: a VBA execution error and Host resource/transaction failures. Losing the original VBA error hides the program defect; losing cleanup panic causes hides possible adapter corruption. The aggregate must preserve all causes without attempting unsafe repeated terminal operations.

## Commit

- `a0dbf31f` — add public-boundary Rollback + Close panic aggregation regression.

## Verification

Committed but not executed. No gofmt, focused test, full suite, race, vet, or Windows/amd64 pass is claimed.

## Next

- Validate the focused tests on a runner with actionable logs.
- Exercise `On Error Resume Next` at the public procedure boundary and distinguish handled VBA errors from post-execution Host Commit failures.
