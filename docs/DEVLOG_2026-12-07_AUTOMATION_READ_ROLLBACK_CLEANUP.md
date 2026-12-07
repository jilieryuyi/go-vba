# 2026-12-07 — Retain Read owner after Rollback-time final Release failure

## Defect

A transaction Read pins its snapshot owner, then clones the pinned value outside the transaction mutex. Rollback can concurrently close the transaction and detach its private owners. The owner defers its cleanup while the Read pin is active. When Read finishes, `finishSnapshot` performs the deferred Close.

If that final Release fails, `snapshotPinned` returns the cleanup error and retains the failed scope inside the owner. Before this change, however, the transaction had already detached the owner and Rollback had observed the deferred Close as successful. Once the Read stack returned, no transaction-level retry path could reach the owner.

## Fix

After `snapshotPinned` fails, Read now checks the transaction terminal state under `tx.mu`. If Rollback/Commit has already closed the transaction, it merges the pinned owner into the transaction's pending cleanup queue. This preserves the owner-level retry scope and acquisition ordering for `RetryCleanup`. An error from a Read on a still-open transaction does not enqueue or close its live snapshot owner.

## Regression

Added `internal/runtime/automation_owned_reference_read_rollback_cleanup_test.go`. It blocks Read's snapshot clone, rolls back while the pin is active, then makes the deferred final Release fail. The test asserts Read reports the failure, the exact detached owner is retained by the transaction, and RetryCleanup drains it.

## Verification

Source and regression test committed. Runner-backed test execution has not yet been confirmed.
