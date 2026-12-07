# Reentrant clone rollback cleanup

Date: 2026-12-07

## Change

Added `internal/runtime/automation_owned_reference_clone_cleanup_reentrant_test.go` with `TestAutomationOwnedReferenceCloneCleanupStatusIsReentrant`.

This extends the transaction cleanup re-entry coverage from owned-value Release callbacks to the separate `AutomationCloneError.Cleanup` path. The cleanup callback re-enters `RetryCleanupStatus`; the nested query must return incomplete without blocking or reporting a false success. A transient cleanup failure must keep the clone error queued exactly once, and a later retry must drain it.

The test also checks that the transaction's committed business state is independent from the outstanding clone rollback cleanup state.

## Validation

The regression test and this note are committed. No local Go formatter, compiler, unit tests, race detector, or vet run was available. Check the GitHub Actions run for this commit; runner allocation failures are infrastructure failures and do not establish a test result.
