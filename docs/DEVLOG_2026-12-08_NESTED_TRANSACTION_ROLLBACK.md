# 2026-12-08 — Nested Array/UDT transaction rollback order

## Delivered

Added `internal/runtime/object_reference_transaction_nested_rollback_test.go` with a nested acquisition scenario:

- An outer UDT acquires an `Alpha` object lease.
- A nested Array contains an inner UDT; its `Beta` field returns a non-nil lease together with an error.
- The following `Gamma` field panics during `RetainObjectReference`.
- Both acquired leases fail their first rollback Release attempt, forcing the transaction to retain both cleanup obligations.

## Assertions

- The propagated panic remains discoverable with `errors.Is`.
- `PendingObjectReferenceCleanup` remains discoverable with `errors.As`.
- Rollback releases in strict reverse acquisition order: Beta, then Alpha, even across the Array/UDT boundary.
- Retry preserves that order, completes both leases, and a further retry performs no duplicate Release.

This complements the direct UDT partial-lease/panic test and the mixed nested cleanup panic/retry test. It exercises transaction acquisition rollback specifically, not only post-clone close traversal.

## Verification

Commit: `16e6787db758a68973374ca79b0cadd73be5ada0`.

No local Go toolchain was available and no workflow run was returned for this commit. The test is committed but unexecuted; do not claim gofmt, compilation, tests, race, vet, or Windows validation passed.
