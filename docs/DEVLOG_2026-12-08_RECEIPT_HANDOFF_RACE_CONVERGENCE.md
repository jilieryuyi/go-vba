# Receipt publication handoff race and recovery convergence

Date: 2026-12-08

## Regression added

Added `TestReceiptHandoffRaceConvergesWhenNewOwnerUpgradesStaleApplyingReceipt` to `host_argument_transaction_fenced_mutation_adapter_test.go`.

The test deliberately injects an ownership handoff between the old owner's successful lease-token validation and the high-water check:

1. Worker 1 owns Epoch 1 and begins publishing an Applying receipt.
2. Lease-token validation succeeds for Worker 1.
3. During the high-water read, the test releases Worker 1 and acquires Worker 2 at Epoch 2, while returning the already-read Epoch 1 value. This deterministically models the TOCTOU window.
4. Worker 1's receipt publication is allowed to complete with Epoch 1. This demonstrates that the guard is not a cross-store linearizable transaction.
5. Worker 2 resumes reconciliation. The receipt's Applying state is upgraded to Epoch 2, the Host is freshly observed, the mutation is applied through the epoch-2 lease-bound adapter, and the durable receipt becomes Applied at Epoch 2.

The test verifies the Host state reaches ExpectedAfter and the final durable receipt is Applied with Epoch 2.

## Correctness interpretation

Receipt publication is progress metadata, not permission to mutate Host state. The implementation intentionally tolerates a stale Applying receipt that wins this narrow publication race, because the successor can monotonically upgrade it and must re-observe authoritative Host state before deciding whether to retry.

This does not make the receipt store and lease store atomic. It establishes a tested convergence rule for the modeled race. The actual Host side effect continues to require atomic fencing inside the Host adapter; no receipt state can authorize a stale Host write.

## Validation

The test and documentation are committed. Go formatting and tests have not been executed locally. CI runner allocation remains the outstanding validation dependency.
