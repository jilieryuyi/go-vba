# Atomic Host fixture rollback semantics

Date: 2026-12-10

## Change

Hardened the in-memory atomic Host adapter conformance fixture so rejected operations do not leak a fencing high-water update.

Previously, the fixture advanced the operation epoch before checking the idempotency receipt and expected state. A real database transaction would roll back that high-water write when a later receipt-content or state comparison failed. The fixture now advances the high-water only along successful commit paths:
- successful first application;
- successful replay of an identical receipt;
- successful reconciliation when the Host is already at ExpectedAfter.

A stale epoch, same-key/different-content conflict, missing state, or third-state conflict leaves the high-water unchanged.

## Tests added

- `TestAtomicFencedHostLedgerRejectedMutationDoesNotAdvanceEpoch`
- `TestAtomicFencedHostLedgerKeyConflictDoesNotAdvanceEpoch`

These tests guard an important transaction semantic: failed attempts must not partially commit fencing metadata.

## Scope

This remains a test-only in-memory model. It validates rollback semantics at the modeled commit boundary, not durable database rollback, process-crash recovery, cross-process locking, or Office/COM atomicity.

## Validation

The GitHub Actions jobs for the prior commit failed before runner initialization (empty runner name and no step records). A rerun was attempted; logs were unavailable. The new tests have not yet been executed by a Go runner.
