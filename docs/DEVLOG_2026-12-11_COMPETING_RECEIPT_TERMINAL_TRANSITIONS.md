# Concurrent competing terminal receipt transitions

Date: 2026-12-11

- Extended `host_argument_transaction_mutation_receipt_store_test.go` with `TestFileMutationReceiptStoreConcurrentCompetingTerminalTransitions`.
- Seeds one durable Applying receipt, then races two independent file-store handles attempting mutually exclusive terminal outcomes: Applied and Conflict.
- Requires exactly one Save to win and exactly one to fail with `ErrHostArgumentTransactionMutationReceiptConflict`.
- Reopens the journal and verifies the winning terminal state is durable and the version chain is contiguous (1, 2), with no competing terminal frame.
- Code commit: `64711ac`.
- Validation: not run in this session; no gofmt, unit, race, vet, or platform pass is claimed.
- This tests the file journal's no-replace publication boundary. It does not atomically couple receipt persistence to the separate registry WAL or to an external Host mutation.
