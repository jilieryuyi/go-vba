# Clone cleanup obligation deduplication

Date: 2026-12-07

## Production change

Updated `internal/runtime/automation_owned_reference.go`:

- Added `enqueueCloneCleanupLocked`, the single queue insertion path for clone rollback cleanup.
- Deduplicates by `*AutomationCloneError` identity.
- Ignores nil errors and clone errors without a cleanup scope.
- Uses the helper both when StageBatch captures a clone failure and when RetryCleanupStatus restores failed clone cleanup obligations.

This closes the gap where repeated observations of the same clone rollback could add duplicate queue entries and cause redundant retry attempts.

## Regression coverage

Added `internal/runtime/automation_owned_reference_clone_cleanup_dedup_test.go`:

- Repeated insertion of the same clone error yields exactly one pending obligation.
- Nil and cleanup-less clone errors are ignored.
- A failed cleanup remains queued exactly once after a retry pass.

## Validation

Changes are committed, but no local gofmt, compile, unit test, race detector, or vet run was available. GitHub Actions runner-backed validation remains required.
