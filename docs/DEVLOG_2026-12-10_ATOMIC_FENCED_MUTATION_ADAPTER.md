# Explicit idempotency key at the fenced Host mutation boundary

Date: 2026-12-10

## Change

Added `HostArgumentTransactionAtomicFencedMutationAdapter`, a stronger Host contract that receives the stable mutation idempotency key and fencing epoch as explicit arguments. The contract requires the Host to atomically validate the fencing epoch, deduplicate the key, compare the authoritative state, apply the mutation, and persist its idempotency receipt.

Added `NewHostArgumentTransactionAtomicFencedMutationAdapterBridge` to adapt this stronger contract to the existing lease-backed coordinator interface. The bridge derives the key from the validated operation request and mutation sequence; integrations no longer need to duplicate that key derivation at every call site.

## Regression coverage

- Verify the bridge passes the deterministic key, exact request/mutation identity, and fencing epoch.
- Verify zero sequence and zero epoch are rejected before Host apply.
- Verify Host receipt-commit errors propagate unchanged.
- Verify nil adapter configuration is rejected.

## Correctness boundary

The bridge only transports the key and epoch. It does not create a transaction across GoVBA and an arbitrary external Host. The concrete Office/COM or database adapter must atomically enforce key uniqueness, epoch fencing, state comparison, mutation, and receipt persistence within the Host's own consistency boundary.

## Validation

Tests and formatting have not been executed in this environment. Keep focused/full tests, race, vet, and Windows Automation validation open until an actionable runner is available.
