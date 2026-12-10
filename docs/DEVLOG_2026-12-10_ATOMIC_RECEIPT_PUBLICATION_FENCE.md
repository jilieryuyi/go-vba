# Atomic receipt publication under recovery lease fencing

Date: 2026-12-10

## Problem identified

The epoch-guarded receipt store previously performed three separate operations:

1. Validate the active lease token and epoch.
2. Read the operation epoch high-water mark.
3. Append the receipt to the receipt journal.

A lease takeover could occur between these checks and the receipt append. A stale owner could therefore publish an old-epoch receipt after the successor acquired ownership. Host-side fencing still protected the external mutation, but the local receipt publication boundary itself was not atomic with lease ownership.

## Change

Added `PublishReceiptWithActiveRecoveryLease` to the file-backed recovery lease store. It acquires the same per-operation cross-process recovery gate used by lease Acquire/Release, validates the active marker and durable epoch high-water mark, and executes the receipt publication callback before releasing the gate.

The epoch-guarded receipt store uses this path when its lease validator and high-water provider are the same file-backed lease store instance. Custom implementations retain the previous validator/high-water fallback and should implement an equivalent atomic publication contract if they require cross-process fencing.

## Regression

Added `TestReceiptPublicationHoldsRecoveryGateAcrossDurableSave`:

- Owner epoch 1 enters receipt publication and holds the recovery gate.
- A concurrent Release cannot complete while the receipt publication callback is in flight.
- After publication completes, Release succeeds and a successor acquires epoch 2.
- The old guarded store is rejected and cannot overwrite the persisted epoch-1 receipt after takeover.

This closes the local receipt publication TOCTOU gap for the built-in file-backed lease/receipt pairing. Host-side atomic fencing remains separately mandatory for actual Office mutations.

## Validation

No local Go execution is available in this session. GitHub Actions currently reports runner allocation failures (runner_id 0, zero steps), not test execution results.
