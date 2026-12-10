# Environment-first Clone Rollback retry race

Date: 2026-12-11

## Regression

Added `TestExternalCloneRetryCannotStealEnvironmentInFlightRetry` in `internal/interpreter/environment_inflight_clone_cleanup_close_test.go`.

The test lets Environment.Close pass its status preflight and enter a blocking Host Release callback. A secondary owner then retries the same pending handle. It must receive `ErrObjectReferenceReleaseInProgress`, without executing a duplicate Release or taking ownership of the Environment's detached retry batch.

After the callback is released, Environment.Close completes. A later Retry is idempotent, the Host Release count remains exactly two (one injected failure and one successful retry), and the Environment queue is empty.

## Coverage relationship

This complements:
- `TestEnvironmentClosePreservesCloneCleanupRetainedDuringExternalRetry` (external owner enters Retry first).
- `TestPendingObjectReferenceCleanupRejectsConcurrentRetryAndCompletesOnce` (runtime-level retry serialization).

Both owner orderings are now covered deterministically.

## Commit

- `b9c00e8a8b137521d2640f35be9700a46d0ae4aa` — regression test.

No local Go test/race/vet/gofmt validation is available. CI execution evidence must be checked separately.
