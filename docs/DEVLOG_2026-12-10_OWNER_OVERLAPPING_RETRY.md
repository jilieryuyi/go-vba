# Overlapping owner-token cleanup retries — 2026-12-10

## Change

Added `TestOwnerTokenConcurrentRetryDoesNotDoubleReleasePendingCleanup` to `internal/runtime/object_reference_owner_pending_cleanup_registry_test.go`.

The test registers a real rollback cleanup, closes owner admission, and starts `RetryPendingCleanups`. While the first retry is blocked inside the Release callback, a second caller invokes the same owner-level retry API.

Assertions cover:
- the overlapping retry is rejected with `ErrObjectReferenceReleaseInProgress`;
- the Release callback is not invoked a third time;
- the pending registry continues to report one handle and one reference while retry is active;
- after the first retry completes, the registry drains to zero.

## Validation

The test and its follow-up API-only lifecycle assertion correction were committed as:
- `b1f436fd`
- `f7dee9ef`

No local Go test execution is available through the GitHub connector. The latest Actions runs have failed before any job steps were created, so this test remains unverified by CI.
