# 2026-12-07 — Do not retain completed Host Lease cleanup handles

## Finding

The lease acquisition unwind path always returned or attached its `releaseAll` closure after an acquisition error or panic, even when every previously acquired lease had already been released successfully. The closure was then retained by `EvaluationContext` as a pending cleanup obligation. It was harmless when retried because its internal lease list was empty, but it was stale lifecycle state and contradicted the context's retry-only-failed-resources contract.

## Implementation

Updated `acquireHostArgumentLeases` so acquisition error, nil release callback, and acquisition panic paths expose a retry closure only when the cleanup attempt itself failed. The cleanup closure continues to retain exactly the failed release suffix in LIFO order.

## Regression tests

Added:

- `TestAcquireHostArgumentLeasesDoesNotRetainSuccessfulPanicCleanup`
- `TestAcquireHostArgumentLeasesDoesNotRetainSuccessfulErrorCleanup`

Both verify earlier leases are released, the original acquisition failure remains discoverable, and no retry closure is retained after successful cleanup.

## Validation

Production code and regression tests are committed. No local Go test execution is available in this session. Previous GitHub Actions jobs have reported failure with no runner steps; the current commit's CI result must be checked separately.
