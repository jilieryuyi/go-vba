# 2026-12-08 — Multi-branch Array rollback order

## Delivered

Added `internal/runtime/object_reference_transaction_multi_branch_rollback_test.go` with an outer UDT containing an Array of three UDT records:

- Outer `Alpha` acquires first.
- Array element 1 acquires `Beta`.
- Array element 2 acquires `Gamma`, then `Omega` panics during retain.
- Array element 3 must never be visited after the panic.

All three acquired leases fail their first rollback Release attempt.

## Assertions

- The original second-branch retain panic is discoverable through `errors.Is`.
- The propagated panic exposes `PendingObjectReferenceCleanup` through `errors.As`.
- Rollback order is globally reversed across outer UDT and multiple Array elements: Gamma, Beta, Alpha.
- The later Array element is not visited.
- Retry releases the retained obligations in the same order and a second retry is idempotent.

This extends the prior single nested Array/UDT regression to multiple array entries and proves that acquisition rollback is not accidentally scoped to the innermost record.

## Verification

Test commit: `3c1d6aa2599e3ca84d24d14e8e7acb1d4d20527a` (after assertion correction).

No local Go command was run. The repository's latest Actions run for the prior batch had both jobs fail before exposing step records or logs. This new test is committed but unexecuted; compilation and test results remain unverified.
