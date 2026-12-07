# Devlog — retain nested clone rollback cleanup (2026-12-07)

## Problem

A snapshot can fail while cloning a nested SAFEARRAY after earlier elements have already been cloned. `CloneOwnedAutomationValue` correctly rolls back acquired references and returns an `AutomationCloneError` when rollback Release fails. However, `AutomationOwnedValue.snapshotPinned` previously returned that error without transferring the nested error's retry scope to a longer-lived owner.

Because Snapshot returns no value on this path, the nested rollback scope could become unreachable.

## Fix

Updated `AutomationOwnedValue.snapshotPinned`:

- Detect `AutomationCloneError` through wrapped errors.
- Transfer its cleanup scope into the source owner's `pendingCleanup`.
- Preserve the original clone and final-snapshot errors for the caller.
- Reuse the existing owner cleanup/retry machinery rather than introducing a second cleanup queue.

## Regression coverage

Added `automation_owned_value_snapshot_nested_clone_retry_test.go`:

- First array element clones successfully.
- Second element's Clone fails.
- Rollback Release for the first cloned element fails once.
- The Snapshot error retains the nested cleanup error.
- `RetryPendingCleanup` retries and completes the failed Release.

Also normalized formatting of the recently added Begin/snapshot retry tests.

## Verification

GitHub Actions previously failed in both Go 1.23 and Windows native Automation jobs. Job-log downloads returned 404, and the run exposed no diagnostic artifacts. Formatting was normalized for the newly added retry tests, but no local full-suite result or green CI result is claimed.

## Next

- Verify CI and obtain diagnostics from the workflow artifacts.
- Audit all public methods that return errors wrapping `AutomationCloneError` to ensure every failed cleanup scope remains reachable.
- Exercise nested SAFEARRAY aliasing and rollback ordering under the race detector.
