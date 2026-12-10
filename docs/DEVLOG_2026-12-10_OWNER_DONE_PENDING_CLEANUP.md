# Owner Done and pending cleanup retry — 2026-12-10

## Change

Added `TestOwnerTokenDoneWaitsForRegisteredPendingCleanupRetry` in `internal/runtime/object_reference_owner_test.go`.

The test registers a pending cleanup containing an owner-token-tracked lease, closes admission, and exercises the actual owner-level retry path. It verifies:
- `AcquisitionsDone` closes once clone acquisition has drained;
- a failed Host Release leaves the cleanup registered and `Done` open;
- a subsequent `RetryPendingCleanups` releases the lease;
- the registry becomes empty and `Done` closes only after the final lease is released.

This pins the distinction between acquisition completion and full owner drain at the registry/retry boundary.

## Commit

- `1636eaf3` — add Done/pending-cleanup lifecycle regression test.

## Validation

No local Go test execution is available in this workflow. GitHub Actions is required for executable validation; recent workflow runs have failed before test steps were created.
