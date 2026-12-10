# Registry fencing handoff regression — 2026-12-10

## Coverage added

Added `TestMemoryHostArgumentTransactionRegistryFencingEpochHandoffRejectsOldOwner`.

The test executes a complete deterministic owner handoff:

1. Reserve a Prepared operation.
2. Publish recovery epoch 1 and record CommitDecided under epoch 1.
3. Publish successor epoch 2.
4. Attempt to complete the commit using epoch 1; require stale-epoch rejection.
5. Attempt Unknown -> Aborted with authoritative evidence using epoch 1; require stale-epoch rejection.
6. Verify the operation remains CommitDecided, the irreversible decision marker remains true, epoch 2 remains the high-water mark, and no result token was published by the stale owner.
7. Complete the commit using epoch 2.

This specifically verifies that the Registry state transition and the abort-evidence path both enforce the same persisted epoch high-water mark after takeover.

## Boundary reminder

Registry fencing prevents stale workers from advancing durable operation metadata. It does not replace Host-side fencing: actual Host writes must still atomically validate the active owner token and epoch with compare-and-apply.

## Validation status

The test is committed, but GitHub Actions currently provides failed runs without usable step logs. No passing test claim is made.
