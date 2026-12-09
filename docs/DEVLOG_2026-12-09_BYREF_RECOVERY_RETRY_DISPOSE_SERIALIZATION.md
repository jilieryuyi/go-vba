# ByRef recovery retry and Dispose serialization

Date: 2026-12-09

## Change

Added `TestByRefRecoverySerializesRetryAndBlocksDisposeUntilCallbackReturns` to `internal/interpreter/class_byref_recovery_lease_release_retry_test.go`.

The test blocks a Host `Write` callback after a recovery task has entered the active state, then exercises two competing operations against the same class instance:

- A second task retry must return `errHostByRefRecoveryInProgress`.
- Dispose must return `ErrClassInstanceByRefRecoveryInProgress` without marking the instance disposed.
- The first Host callback remains the only write while blocked.
- Once the callback returns, the recovery queue drains and Dispose succeeds.

This is a concurrency regression for the class-instance lifecycle boundary. It intentionally does not assert that EvaluationContext itself is safe for concurrent use; the tested synchronization contract is scoped to one class instance's recovery gate and Dispose barrier.

## Commit

- `4773ff26b6a50a285794674a796e348967dce901`

## Validation

The source was committed. No passing Go test execution is confirmed in this session. Run gofmt and the focused test, then full tests, race detector, and vet. In particular, the new regression should be run repeatedly and under `-race` to validate the synchronization boundary.

## Next

Inspect whether disposal and retry guards remain correct when the callback panics, and whether a callback panic leaves the task recoverable without allowing Dispose to cross the unresolved obligation.
