# Development status addendum — Windows cross-process staging recovery exclusion

Date: 2026-12-11

## Change

Added `TestWindowsStagingStoreReopenRecoveryWaitsForCrossProcessWriterLease`.

The regression starts a child process that acquires the staging writer lease and remains alive. The parent then places an exact-name orphan staging temp in the directory and attempts to reopen the store:

- Startup recovery must fail with `ErrHostArgumentTransactionStagingWriterOwned`.
- The orphan temp must remain byte-for-byte unchanged while the child owns the lease.
- After the child releases the lease, reopening the store must complete recovery and remove the orphan temp.

The test reuses the existing subprocess lease helper and is skipped on non-Windows platforms because Windows startup orphan recovery is the behavior under test.

## Commit

- `0607c795e42072efa5e5ff83594aef627dc7911d` — cross-process recovery exclusion regression.

## Validation

Not run in this session. No Windows runtime, cross-compilation, gofmt, full test, race, or vet success is claimed. The repository's recent Actions runs have repeatedly failed before runner allocation with empty step lists; this new commit must be checked for an actual runner result.

## Next

Run this test on a real Windows runner. Then add the complementary two-process handoff case where the first process exits after releasing its lease and a second process performs recovery, confirming that cleanup is not merely blocked correctly but also proceeds across process boundaries.
