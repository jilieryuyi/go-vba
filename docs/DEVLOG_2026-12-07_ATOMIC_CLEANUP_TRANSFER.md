# 2026-12-07 — reserve cleanup sequence at ownership transfer

## Audit finding

The stable-order helper still had a small scheduling gap in batch and transaction termination paths: owners were detached from their source state under `tx.mu`, then `closeOwners` reacquired `tx.mu` to assign sequence numbers. Another goroutine could enqueue a newer cleanup obligation in that gap and obtain an earlier sequence.

Affected transfer points:
- StageBatch replacing previous staged owners.
- Commit transferring old cell owners plus private snapshots/staged values.
- Rollback and Commit-conflict detaching transaction-private owners.
- StageBatch validation/closed-state failure paths cleaning newly cloned candidates.

## Production fix

Added `reserveCleanupOrderLocked` and `reserveCleanupOrder`.

- StageBatch reserves old owners before releasing `tx.mu`.
- StageBatch failure branches reserve candidate owners before unlocking; clone failure uses the lock-taking wrapper before cleanup.
- `detachPrivateOwnersLocked` reserves all detached snapshots and staged values atomically with the detach.
- Commit reserves old cell owners and all detached private owners before releasing `tx.mu`.
- `closeOwners` retains an idempotent reservation for internal/legacy callers, but normal ownership-transfer paths now reserve at the transfer boundary.

No external Release callback runs while `tx.mu` is held.

## Regression test

Added `TestAutomationOwnedReferenceBatchReservesAllOwnersBeforeReentrantRelease`.

A batch contains older owners A and B. Cleanup releases B first; B's callback enqueues newer C. Both batch owners fail their first Release. The pending queue must retain acquisition order A, B, C, so the retry callbacks are C, B, A.

Expected full callback sequence: `B, A, C, B, A`.

## Commits

- Atomic reservation at ownership transfer: `ebdb04e8bd640ca733d3cb3610ca24e016b90774`
- Multi-owner reentrant regression: `d2002adff7e4e2dae29afb1f52e7b5a4e74c50a5`
- Regression fixture cleanup: `03320fcf6cead819d0b44b55e091792216175e11`

## Verification

No local Go compiler/test/race/vet execution was performed. CI must actually allocate a runner and execute steps before any passing claim is made.

## Next

Audit resource ownership transfer beyond the transaction's own pending list:
- Verify staged owners moved into cells no longer retain cleanup-order metadata.
- Verify cell-owned cleanup and transaction-owned cleanup cannot both claim the same `AutomationOwnedValue`.
- Inspect retry queue memory retention and nil/duplicate handling.
- Review Stage/StageBatch concurrency semantics for a transaction that remains open while another goroutine stages or commits.
