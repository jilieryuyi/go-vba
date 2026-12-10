# Owner retry batch panic recovery — 2026-12-10

## Change

Added `TestOwnerTokenRetryPendingCleanupsRestoresBatchAdmissionAfterPanic` to the owner pending-cleanup registry tests.

The fixture creates a real failed rollback cleanup whose next Release attempt panics. The test verifies that:
- `RetryPendingCleanups` propagates the callback panic;
- the pending handle and its reference remain registered;
- the deferred owner-level batch claim is released;
- a subsequent owner-level retry is admitted and completes the cleanup;
- the release callback count is exactly the expected initial failure, panic, and successful retry.

This covers the owner-level serialization guard independently of the existing per-handle panic-recovery tests.

## Commit

- `f1d22337` — add owner retry batch panic recovery regression test.

## Validation

No local Go test execution is available in this workflow. GitHub Actions must provide the executable test result; recent runs have failed before job steps were created.
