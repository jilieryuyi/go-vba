# Session handoff: WAL + lease + receipt crash/reopen

Date: 2026-12-10

## Completed

- Added `TestWALLeaseReceiptCrashReopenPreservesPreparedRecoveryBoundary`.
- Child process persists Prepared -> CommitDecided, acquires recovery lease epoch 1, persists the WAL fencing epoch and Applying receipt, closes the WAL, then exits without releasing its lease.
- Parent reopens the WAL and receipt journal, verifies CommitDecided(epoch 1) and Applying(epoch 1), confirms stale lease fail-closed behavior, performs explicit verified stale cleanup, acquires epoch 2, and advances both WAL and receipt metadata to epoch 2.
- The successor then models Host state already at ExpectedAfter (the mutation may have reached Host before the crash). Reconciliation performs one fresh Observe, records Applied(epoch 2), and proves Apply was not called again.
- Receipt intentionally remains Applying pending authoritative Host re-observation; no external side effect is assumed complete.

## Commits

- `3e722ed1f34c8fa32e93a825742f7d0e3aaebc73` — subprocess crash/reopen regression.
- `9f887d4fabc3503584d5dbf297f7ec92ac94a37e` — detailed development log.
- `ca4948c84b3500d479518c8b1972d6771fc4907f` — Host re-observation after crash regression.
- `152679f5b834f52f89fa6df7f5e6d9857cceb9ba` — clarified crash-window development log.

## Validation

No local Go test execution is available in this session. Check Actions; runner allocation failures with runner ID 0 and no steps are not passing test results.

## Next

1. Verify this test compiles and passes on Linux, macOS, and Windows CI.
2. Add crash-window tests around receipt file publication versus directory sync.
3. Add a Host adapter contract test requiring authoritative Host re-observation when a receipt remains Applying.
4. Preserve the distinction between durable local coordination and atomic external Office Host effects.
