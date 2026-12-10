# Rejected Host transaction cleanup reentrancy

## Defect

`HostArgumentTransactionRejectedCleanupError` invoked adapter `Close` while holding its state mutex in `RetryCleanup` and owner cleanup callbacks. It also called `HostArgumentTransactionCleanupOwner.RetainHostArgumentTransactionCleanup` while holding that mutex. Both are external callbacks. A callback that re-entered the cleanup error (for example, by calling `RetryCleanup` or `Error`) could deadlock.

## Change

- Snapshot the retained transaction and mark cleanup in progress under the mutex.
- Release the mutex before invoking adapter `Close`.
- Reacquire the mutex only to clear the in-progress marker and discharge the handle after successful Close.
- Register ownership-transfer callbacks without holding the state mutex; mark ownership transferred only after successful registration.
- Return `ErrHostArgumentTransactionCleanupInProgress` for concurrent/reentrant attempts rather than entering an external callback twice.
- Preserve the original rejected-Begin and initial Close errors for diagnostics after a successful retry.

## Regression coverage

The idempotent transaction tests now cover reentrant RetryCleanup from adapter Close, reentrant RetryCleanup during cleanup-owner registration, and concurrent retries with the explicit in-progress result.

## Validation

The implementation, tests, API contract comment, and this record are committed to `main`. No local test execution is claimed. CI must be checked on the resulting commit.
