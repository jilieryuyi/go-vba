# Host-effect recovery after receipt journal reopen

Date: 2026-12-08

## Regression added

Added `TestReceiptAndHostRecoveryConvergeAcrossStoreReopenAfterHostEffect`.

The test exercises the important crash point between the Host side effect and the terminal Applied receipt:

1. Worker 1 acquires a recovery lease and persists an Epoch-1 Applying receipt.
2. The fenced Host adapter applies the mutation at Epoch 1.
3. The test releases the lease while deliberately leaving the receipt in Applying, modeling process loss after the Host effect but before receipt completion.
4. The receipt store is reopened from the same durable directory.
5. Worker 2 acquires a strictly higher lease epoch and resumes reconciliation.
6. The new owner upgrades the receipt epoch, observes Host state, detects ExpectedAfter, and persists Applied without replaying the mutation.

Assertions cover the reopened durable receipt, successor epoch, Host state, exactly one effective Host mutation, and exactly one Host apply attempt.

## Why this matters

A durable Applying receipt is ambiguous by design: the process may have crashed before Host apply, during an unknown Host outcome, or after Host apply but before receipt completion. Recovery must not infer the outcome from the receipt. It must re-observe authoritative Host state and only apply when the state still equals ExpectedBefore. This test covers the after-effect/before-terminal-receipt crash window using the file-backed receipt journal and fenced adapter contract.

## Validation

Committed test and documentation changes. Go formatting and tests have not been executed locally; Actions runner allocation failures remain the current validation blocker.
