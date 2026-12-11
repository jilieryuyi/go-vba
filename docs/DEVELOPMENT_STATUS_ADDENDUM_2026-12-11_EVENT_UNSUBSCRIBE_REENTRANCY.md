# Native event unsubscribe reentrancy — 2026-12-11

## Problem

The unsubscribe closure held its state mutex while running synchronous COM teardown through the owning STA. If an external caller entered teardown while an event callback on that STA re-entered the same closure, the callback could block on the mutex while the external caller waited for the STA: a lock/STA deadlock.

## Changes

- Extracted `newNativeAutomationEventUnsubscribe` to own the close state machine.
- The closure now marks teardown in progress under the mutex, releases the mutex before COM/STA cleanup, then records success or restores retryability.
- A concurrent/reentrant close is rejected deterministically with an "already in progress" panic instead of blocking the STA.
- A failed cleanup remains retryable; successful cleanup remains idempotent.
- A panic from the cleanup implementation also restores the in-progress state so a later call can retry.

## Regression tests

Added Windows/amd64 tests for:
- STA-style synchronous reentry from within the cleanup callback, with a bounded deadlock guard.
- Cleanup failure followed by successful retry and idempotent subsequent close.
- Concurrent close rejection while the first cleanup is blocked.

## Commits

- `47753138d55d46a3d47382f92928b837d010e1e8` — release unsubscribe mutex before STA cleanup.
- `1fd84e7d79cca950e7ba7926621703285729e5b7` — reentry, retry, and concurrent-close tests.
- `921a7076c50fa920e09cb99ec3efe03244838199` — restore retryability if cleanup panics.

## Validation

Tests have been added but not executed. The repository CI workflow is configured for Linux Go 1.23 formatting/tests/race/vet and Windows Go 1.23 native Automation tests, but the recent commits currently have no visible workflow runs through the available commit-run query. No passing test result is claimed. Formatting and Windows execution remain unverified.

## Next

- Run focused Windows tests for the new unsubscribe state machine.
- Exercise reentrant unsubscribe through `NativeAutomationEventSource.SubscribeAutomationEvent` with an in-flight Invoke, not only the extracted closure helper.
- Run the complete CI quality matrix and inspect uploaded diagnostics.
