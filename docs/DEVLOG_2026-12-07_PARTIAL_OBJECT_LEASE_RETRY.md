# Retry Cleanup for Partially Acquired Object Reference Leases

Date: 2026-12-07

## Finding

`ObjectReferenceOwner.RetainObjectReference` can return both a non-nil lease and an error. This represents a partially acquired native reference that still needs cleanup. The previous implementation called `lease.Close()` immediately. If that Release failed, the lease was lost from the ownership transaction and could not be retried.

## Change

- When Retain returns a non-nil lease together with an error, register that lease with the current `objectReferenceTransaction`.
- Return the original retain error; the transaction's normal rollback now closes the partial lease.
- If rollback Release fails, `PendingObjectReferenceCleanup` preserves the lease and exposes the retry handle through the joined error.
- Successful retry is remembered by the per-reference close state, so a later Retry does not Release twice.

## Regression

Renamed and expanded the previous partial-lease test to `TestCloneOwnedObjectReferencesRetriesLeaseReturnedWithRetainError`. The test injects a first Release failure, asserts both retain and Release errors are discoverable, extracts the pending cleanup, retries successfully, and verifies a completed cleanup is not repeated.

## Verification

- Runtime: `f2105080e096353f5e7058fa8da8fd96ad34656f`.
- Test: `1af762da619039e4e3d63fec1f06b8b88252e7d4`.
- Actions run `47679054815` was re-run once. Both jobs again report failure with `steps: null` and no log URLs; direct job-log retrieval returned HTTP 404 (`BlobNotFound`). This is insufficient to determine whether Go commands executed. No local gofmt/go test/race/vet execution is claimed.
