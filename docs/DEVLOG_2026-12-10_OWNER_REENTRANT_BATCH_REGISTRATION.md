# Reentrant owner cleanup registration during a retry batch — 2026-12-10

## Coverage added

Added `TestOwnerTokenRetryRetainsCleanupRegisteredReentrantlyDuringBatch`.

The test prepares two independent failed clone rollback handles. The first handle's Release callback registers the second handle with the same `ObjectReferenceOwnerToken` while `RetryPendingCleanups` is processing its detached snapshot.

It verifies that:
- the first batch completes the original handle;
- the reentrantly registered handle remains visible in the owner registry;
- the newly registered handle is not incorrectly treated as part of the detached snapshot;
- a subsequent retry drains the remaining handle.

This protects the intended reentrancy contract introduced by the owner-level batch serialization: the batch is stable, while new work remains queued for a later pass.

## Commits

- `422df0e9` — initial regression test.
- `4eaf8f99` — remove an unnecessary fixture clone that could leave an unowned pending cleanup.

## Validation

No local Go execution was available. The GitHub Actions workflow continues to report failures with zero job steps; this does not provide a Go test result. The new test remains pending executable CI validation.
