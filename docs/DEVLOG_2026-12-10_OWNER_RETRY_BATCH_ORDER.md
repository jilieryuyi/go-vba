# Owner-token cleanup batch serialization — 2026-12-10

## Problem

Per-handle `PendingObjectReferenceCleanup.Retry` prevents the same handle from releasing twice concurrently. That protection alone does not serialize an owner's full retry pass.

With multiple registered handles, a second concurrent `RetryPendingCleanups` could encounter the first handle in its in-flight state, collect that error, and continue to later handles. This allows later cleanup work to run before the earlier FIFO item has completed.

## Change

`ObjectReferenceOwnerToken` now tracks `pendingRetrying` under its mutex. `RetryPendingCleanups` claims the whole batch before taking its snapshot and rejects an overlapping batch with `ErrObjectReferenceReleaseInProgress`. A deferred release of the batch claim makes the state recover even if a cleanup callback panics.

The per-handle retry guard remains in place; the owner-level guard adds ordering across handles.

## Regression coverage

Added `TestOwnerTokenConcurrentRetryPreservesPendingCleanupBatchOrder`:
- register two independent failed rollback handles in FIFO order;
- block the first handle during its retry;
- invoke a second owner-level retry concurrently;
- assert the second handle is not retried early;
- release the first handle and verify the same batch then advances to the second handle;
- verify the registry drains.

## Commits

- `7657ca96` — serialize owner pending cleanup retry batches.
- `6fc2d987` — test concurrent batch ordering.

## Validation

No local Go test execution is available in this GitHub-only workflow. CI must validate the commits; earlier workflow runs failed before any job steps were created.
