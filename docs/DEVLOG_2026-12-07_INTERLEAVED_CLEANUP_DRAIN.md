# Interleaved cleanup retry and order-map pruning

Date: 2026-12-07

## Regression coverage

Added `internal/runtime/automation_owned_reference_interleaved_cleanup_drain_test.go`.

The test creates an explicitly ordered mixed batch containing an older owner, a clone cleanup, and a newer owner. The newer owner's first Release attempt:

- Re-enters `RetryCleanupStatus` and verifies the non-blocking result is `(false, nil)`.
- Enqueues the same new clone cleanup twice.
- Returns a transient error.

Assertions cover the original batch's LIFO order, clone enqueue de-duplication, preservation of the failed owner's original sequence, next-pass ordering, exactly-once successful clone cleanup, empty queues, empty sequence maps, and final committed/complete lifecycle status.

## Production assessment

The test exercises the existing shared sequence and map-pruning behavior without requiring a production change. It specifically guards against stale `pendingOrder` and `pendingCloneOrder` entries after a mixed retry completes.

## Validation

No local Go toolchain execution was available. CI must execute the Go test suite before this behavior can be considered verified.
