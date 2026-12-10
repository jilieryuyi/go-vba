# Development status addendum — 2026-12-10 Concurrent Close serialization

## Change

Added `TestPublicHostTransactionConcurrentCloseHasSingleCallbackOwner` to `host_argument_transaction_lifecycle_test.go`.

The test blocks the first caller inside the underlying Host `Close` callback, invokes a second adapter `Close` concurrently, and verifies:

- the second caller receives the existing "Close is already in progress" error;
- the underlying Host callback is not invoked a second time;
- the first caller can complete successfully;
- a later Close remains idempotent.

This validates single-owner serialization for concurrent Close attempts without changing the established retry semantics after a failed cleanup or Host Close.

## Commit

- `c97341c367449186727b8205ff53575aeb8a3431` — concurrent Close serialization regression.

## Validation

- Workflow discovery for the commit did not yet return a push run at the time this record was written.
- No local Go test execution, race test, or Windows Automation pass is claimed.

## Follow-up

- Exercise Close racing with an in-flight transaction operation and verify the active-operation condition wakes the closer exactly once.
- Review the cleanup registration admission boundary and document which callbacks may register obligations synchronously versus asynchronously.
- Restore actionable CI job logs; previous runs reported failures but the job-log download endpoint returned `BlobNotFound`.
