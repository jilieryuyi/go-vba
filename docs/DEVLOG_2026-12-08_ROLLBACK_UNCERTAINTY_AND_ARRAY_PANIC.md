# Rollback uncertainty and array Stage panic coverage

## Array Stage panic after partial mutation

The atomic transaction test adapter can now populate private array-value and metadata staging maps before returning a Stage error or panicking. Added `TestHostProcedureArrayStagePanicAfterPartialMutationRollsBackValueAndMetadataBuffers`, which verifies:

- Both private staging maps are empty after successful Rollback.
- Published Host array bounds and declaration metadata remain unchanged.
- The Stage panic cause remains discoverable.
- Commit is not attempted.

## Rollback failure means unresolved private state

The fixture can simulate an adapter that returns a Rollback error without clearing private staged data. Added `TestHostArgumentTransactionRollbackFailureRetainsUnknownPrivateStagingState`. It verifies the public outcome is `rollback-failed`, the staged state remains visibly unresolved, and GoVBA neither retries Rollback implicitly nor calls Commit.

The runtime interface documentation now states the contract explicitly: successful Rollback discards all staged scalar/array/metadata changes; a Rollback error or panic leaves adapter-private state unknown; the caller must not Commit or automatically retry Rollback. Any recovery mechanism is owned by the adapter.

## Close retry coverage

Existing invocation-boundary tests already exercise Close failure followed by teardown retry, Close panic followed by retry, and idempotent repeated context Close after cleanup succeeds. This increment relies on those tests rather than duplicating them.

## Commits

- `57f0951de1c32659a2ee3c520d5d007410310f96`
- `c581d23ad7cc9c7abce7b48c5ea1089c7421c7f3`
- `6703f8754ea8a7f88fecfec5dd347c2c5af7d182`
- `71457a78ba9ab9c35256f62ee3dd2aebf0be9380`
- `d60ea105aa8bca60627f631aeaff777a720acb53`
- `6e638a22a47cb2e2b75b727fb90656abad466f3e`

## Validation

No local Go execution is confirmed. CI must be inspected for actual runner steps/logs before claiming tests passed.
