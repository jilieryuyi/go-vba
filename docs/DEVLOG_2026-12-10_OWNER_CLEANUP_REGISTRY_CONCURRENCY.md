# Concurrent owner cleanup registry observation — 2026-12-10

## Change

Extended `internal/runtime/object_reference_owner_pending_cleanup_registry_test.go` with `TestOwnerTokenPendingCleanupRegistryConcurrentObservationDuringRetry`.

The test blocks a real pending rollback retry inside its Release callback while 16 goroutines each perform 64 rounds of:
- reading `PendingCleanupStatus`;
- calling `PruneCompletedPendingCleanups`.

It asserts that an in-flight handle remains visible, cannot be pruned, and does not trigger duplicate Release calls. After the blocked retry succeeds, one prune removes the completed handle and diagnostics report an empty registry.

## Validation status

Committed as `543b628f3121509f751f586e2915de72318009c9`. The GitHub Actions run for the preceding commit failed with both jobs reporting empty step arrays; fetching the job log returned BlobNotFound. Therefore this test has not yet been confirmed by CI or a local Go test run.
