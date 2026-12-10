# File recovery lease receipt publication fencing

Date: 2026-12-11

- Added `host_argument_transaction_mutation_batch_recovery_receipt_publication_test.go`.
- Exercises the concrete file-backed lease store's `PublishReceiptWithActiveRecoveryLease`, rather than only the receipt guard's test doubles.
- Acquires and releases owner 1, acquires owner 2 at a strictly newer epoch, then attempts publication with owner 1's retained token/epoch. The call must return `ErrHostArgumentTransactionMutationReceiptStaleEpoch` and must not invoke the publisher callback.
- Confirms owner 2 can publish through the same guarded API.
- Adds a publisher-failure case to ensure the underlying journal/store error is returned unchanged and the callback is invoked exactly once.
- Commit: `25cdf64`.
- Validation: not run in this session; no compilation, unit, race, vet, or platform result is claimed.
- Scope: this verifies receipt-publication fencing at the file lease store boundary. It does not make an arbitrary external Host mutation atomic; Host adapters must enforce token/epoch validation at their own mutation boundary.
