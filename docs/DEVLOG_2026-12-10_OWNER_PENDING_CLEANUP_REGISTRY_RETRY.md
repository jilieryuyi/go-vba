# Owner-token pending cleanup registry during retry — 2026-12-10

## Change

Added `TestOwnerTokenPendingCleanupRegistryPreservesInFlightRetry` in `internal/runtime/object_reference_owner_pending_cleanup_registry_test.go`.

The regression creates a real pending rollback handle, registers it with an `ObjectReferenceOwnerToken`, and blocks a retry inside the external Release callback. While the retry is active, it verifies:

- `PendingCleanupStatus` continues to report one handle and one reference.
- `PruneCompletedPendingCleanups` does not remove the in-flight handle.
- No duplicate Release is issued.

After the retry succeeds, the status reports zero outstanding cleanup work and pruning removes exactly one completed registry entry.

## Rationale

The owner token maintains a diagnostic registry in parallel with Environment's ordered cleanup queue. This test protects the registry contract at the boundary where a cleanup is neither failed-and-idle nor completed, but actively being retried by another lifecycle owner.

## Validation

Committed as `c62750007669c6e4c6925de003ff721b332d60e1`. No local Go toolchain is available through the GitHub integration. Recent Actions attempts have failed before job steps were created (job step arrays are empty), so the test is committed but not yet validated by CI.
