# Receipt epoch takeover with real durable stores

Date: 2026-12-10

## Regression

Added `host_argument_transaction_mutation_receipt_epoch_guard_integration_test.go`:

- `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover`

The test composes the actual file-backed recovery lease store and append-only receipt journal.

Sequence:
1. Acquire durable recovery lease epoch 1.
2. Persist an Applying receipt under epoch 1.
3. Simulate externally verified predecessor death and remove its stale lease marker.
4. Acquire the successor lease, receiving epoch 2.
5. Attempt a terminal receipt write through the predecessor's stale guard and require `ErrHostArgumentTransactionMutationReceiptStaleEpoch`.
6. Let the successor advance the same receipt from Applying(epoch 1) to Applying(epoch 2), then Applied(epoch 2).
7. Reopen the receipt store and verify the terminal state and epoch.
8. Call Release on the predecessor handle and verify it refuses to remove the successor marker; then validate that the successor lease remains active.

This covers the real high-water file, active owner marker, lease validator, receipt journal, and stale-handle release behavior together.

## Boundary

The test proves durable receipt metadata fencing across lease takeover. It does not prove that an arbitrary Office Host write is atomic with lease validation. A Host adapter must still enforce the token/epoch in the same atomic operation as the Host mutation, or use an idempotent publication protocol with authoritative Host-side receipts.

## Commits

- `ad13787c0bebd744c04523392b91721fe30c3e87` — initial real-store integration regression.
- `96a621819a27d048a63bc6fa1d9fc053d6032ee6` — assert stale predecessor release cannot disturb successor lease.

## Validation

No local Go test execution is available in this session. GitHub Actions jobs have continued to fail before runner allocation (runner ID 0, no steps); no passing result is claimed.
