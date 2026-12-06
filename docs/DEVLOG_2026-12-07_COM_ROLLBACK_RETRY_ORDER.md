# Preserve COM Clone Rollback Release Order Across Retries

Date: 2026-12-07

## Finding

The previous rollback path correctly released newly retained references in reverse acquisition order. However, when several releases failed, it stored that failed subset in the same reverse order. `PendingObjectReferenceCleanup.Retry` also walks its stored slice backward, so the first retry reversed the order. If failures persisted, each retry could alternate between reverse-acquisition and acquisition order.

This is a real lifecycle ordering defect in the shared runtime ownership layer, not just the interpreter's indexed-LValue cleanup list.

## Change

- Added `reverseVariantSlice` to normalize retained subsets.
- `objectReferenceTransaction.rollback` now stores failed references in acquisition order after its reverse-order release pass.
- `PendingObjectReferenceCleanup.Retry` normalizes its remaining failed subset before storing it again.
- Every rollback/retry pass therefore releases in reverse acquisition order, regardless of how many consecutive failures occur.

## Regression

Added `TestPendingCloneCleanupRetryPreservesReverseAcquisitionOrder`:
- two references are acquired in order 1, 2;
- rollback attempts 2, 1 and both fail transiently;
- first retry must again attempt 2, 1 and fail;
- second retry must again attempt 2, 1 and succeed;
- a final empty retry must not invoke Release again.

## Verification

- Runtime change: `2bdf0995377ccf97e5fbfc3c2723d1131aaffe7b`.
- Regression: `118676a843dcf2c2d666bc0e07c34dedf81eece3`.
- Actions run `47678766004` reports both Go 1.23 and Windows native Automation jobs as failed, but the Jobs API returns `steps: null` and no log URLs. This does not establish that test commands ran. No gofmt, go test, race, or vet pass is claimed.
- Next: execute focused runtime ownership tests, then interpreter LValue cleanup and panic-unwind tests, followed by the full Go test/race/vet suites.
