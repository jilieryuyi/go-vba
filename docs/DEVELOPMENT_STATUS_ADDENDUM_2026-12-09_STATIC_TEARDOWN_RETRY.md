# Development status addendum — retryable child-first Class Static teardown

Date: 2026-12-09

## Change

Added a regression test for the child-first disposal rule introduced in `classInstance.finishDisposeUnderGuard`.

The test injects a one-time cleanup failure in a procedure-Static Environment and verifies the full retry contract:

- The first disposal reports `ErrEnvironmentCleanupPending` because the parent field Environment still has a live child.
- The failed Static Environment remains attached to the class instance for an explicit retry.
- Parent field cleanup is not entered while child cleanup is incomplete.
- A second disposal retries the Static cleanup, then releases the field Environment exactly once.
- The instance is marked disposed only after both levels complete.

This is a test-only regression addition; runtime behavior and the existing Office Host Adapter boundary are unchanged.

## Verification

The regression is committed to `main`. No local Go toolchain execution is available in this editing session, so formatting, compilation, unit tests, race tests, and vet are not claimed as passing. GitHub Actions must provide a functioning runner before this change can be considered validated.

## Next

Extend the same failure/retry matrix to multiple procedure-Static child scopes, including deterministic teardown order, independent child failures, and reentrant cleanup callbacks. Preserve failed children and never close the parent until every child has completed.
