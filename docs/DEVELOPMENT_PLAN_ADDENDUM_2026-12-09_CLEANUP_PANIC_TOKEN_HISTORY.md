# Development addendum — cleanup callback panic token history

Date: 2026-12-09

## Change

The tracked context-cleanup wrapper now invokes callbacks through the same panic-recovery boundary used by other retryable context cleanup paths. A panic is converted into a cleanup error before the dependency token is updated, so the registry records a `cleanup-failed` event with the original token ID and owner.

Previously, an ordinary returned error was recorded on the token, but a panic escaped the wrapper to the outer queue boundary. The queue retained the callback for retry, yet the token's lifecycle event history omitted that failed attempt. This made the diagnostic ledger incomplete even though ownership itself remained pending.

## Regression coverage

Added `TestTrackedCleanupObligationRecordsPanicAndCompletesSameTokenOnRetry`, which verifies:

- The first callback attempt panics and is converted to an error.
- The outstanding token retains its original ID and owner after the panic.
- The registry records a `cleanup-failed` event tied to that token.
- A later successful retry completes the same token exactly once.
- The final event history contains registration, failure, and completion in order.

## Validation status

The source and test were committed to `main`. No local Go toolchain execution was available in this workflow. The regression must be confirmed by GitHub Actions; do not treat the commit as test-passing until a runner exposes completed Go test steps.
