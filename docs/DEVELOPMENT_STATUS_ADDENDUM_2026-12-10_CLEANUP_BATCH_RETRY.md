# Development status addendum — 2026-12-10 cleanup batch retry

## Change

Added `TestPublicHostTransactionCloseRetainsAllFailedStageCleanupObligations` to `host_argument_transaction_adapter_test.go`.

The test creates two independent staged object snapshots whose native lease release fails during Stage and again during the first Close cleanup retry. It verifies that:
- both cleanup obligations remain queued after the failed retry pass;
- the underlying Host transaction is not closed while either obligation remains;
- a subsequent Close retries both obligations, releases both snapshots, drains the queue, and invokes Host Close exactly once;
- caller-owned source references remain independently releasable.

This is regression coverage only; production cleanup logic was not changed.

## Commit

- `79d3707347694d576d8abe221e0ec5f15fd99025` — preserve all failed stage cleanup obligations across retry batches.

## CI status

Push workflow run `48491570544` completed with failure. Prior runs in this series also failed within seconds and exposed no job logs or uploaded artifacts; the job-log download endpoint returns `BlobNotFound`. The precise failing step remains unknown. No local test, race-detector, or green CI result is claimed.

## Next

- Exercise mixed cleanup batches containing both clone rollback handles and stage snapshots.
- Verify queue restoration and retry ordering when some cleanup entries succeed while others fail.
- Restore CI diagnostics before attributing the rapid workflow failures to source changes or infrastructure.
