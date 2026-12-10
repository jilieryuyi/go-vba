# Mutation receipt epoch guard coverage

Date: 2026-12-10

## Change

Added `host_argument_transaction_mutation_receipt_epoch_guard_test.go` with three focused tests:

- `TestEpochGuardedReceiptStoreRejectsStaleHighWaterBeforeSave`: an owner whose epoch is behind the operation high-water mark cannot publish a receipt.
- `TestEpochGuardedReceiptStoreRejectsInactiveLeaseBeforeSave`: an invalidated lease token cannot reach the underlying receipt store.
- `TestEpochGuardedReceiptStorePublishesOnlyAtActiveHighWaterEpoch`: the matching active epoch reaches the underlying store exactly once with the original receipt.

The tests assert the underlying Save call count, not merely the returned error, so they verify that rejected owners do not publish receipt metadata.

## Boundary

This guard protects receipt publication against stale owners at its validation boundary. It does not replace atomic fencing in the Host adapter: an external Host mutation must still validate the fencing token atomically with its own state change. A separate cross-system transaction cannot be inferred from the local receipt journal.

## Validation

The tests are committed but have not been executed in this session. GitHub Actions runner allocation failures have produced jobs with runner ID 0 and no steps; no passing result is claimed.

## Commit

- `d6af5e09954cf3fe1a1aeb76706fe24dd1fc74c5` — epoch guard boundary tests.
