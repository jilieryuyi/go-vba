# Mutation and receipt fencing across recovery owner handoff

Date: 2026-12-08

## Regression coverage

Extended `host_argument_transaction_fenced_mutation_adapter_test.go` with two handoff regressions:

- `TestLeaseBoundAdapterRejectsDelayedEpochAfterSuccessorAccepted`: the successor establishes Host epoch 2, then an immutable lease-bound adapter carrying epoch 1 attempts the same mutation. The Host adapter must reject it without changing the state or producing another effective mutation.
- `TestEpochGuardedReceiptStoreRejectsDelayedOwnerAfterHandoff`: owner 1's lease is released, owner 2 acquires epoch 2, and owner 1's stale receipt guard attempts to publish an epoch-1 Applying receipt. The active-lease validator/high-water guard rejects it; no receipt is present in the durable receipt journal, and owner 2's lease remains valid.

The original stale-epoch and same-epoch retry/idempotency tests remain in the same file.

## Important boundary

The receipt guard currently performs lease-token and high-water validation before delegating to the receipt store. This test proves rejection when the successor lease is already established before the stale Save begins. It does **not** prove an atomic transaction spanning the lease store and receipt journal if ownership changes between validation and receipt publication. Receipts are progress metadata, not authorization for Host side effects; actual Host mutation fencing must remain atomic inside the Host adapter. A future cross-store serialization mechanism is still needed if the product requires receipt publication itself to be linearizable with lease acquisition.

## Validation

Changes are committed. Go formatting and tests have not been executed locally; Actions runner allocation failures continue to prevent source-level validation.
