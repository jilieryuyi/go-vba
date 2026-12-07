# Reentrant transaction cleanup status

Date: 2026-12-07

## Change

Added `internal/runtime/automation_owned_reference_retry_status_reentrant_test.go` with `TestAutomationOwnedReferenceRetryCleanupStatusIsReentrantAndNonBlocking`.

The regression exercises a Release callback that re-enters `RetryCleanupStatus` while the outer retry owns the cleanup serialization token. The nested call must return promptly with `complete=false` and no error; it must not wait on the callback that invoked it or claim that cleanup is complete.

The first outer pass injects a Release failure and verifies that the owner remains queued exactly once. A later retry succeeds, and `LifecycleStatus` must then report the committed business outcome with cleanup complete.

## Validation

The test and devlog are committed. No local Go compiler, unit test, race detector, vet, or formatting run was performed in this environment. GitHub Actions must provide runner-backed verification before this change is considered tested.
