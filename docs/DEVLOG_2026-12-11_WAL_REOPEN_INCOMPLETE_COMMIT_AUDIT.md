# WAL reopen audit for incomplete commit decisions

Date: 2026-12-11

- Added `TestAuditWALRegistryCommitDecisionWithIncompleteReceiptsAfterReopen` to `host_argument_transaction_mutation_batch_audit_test.go`.
- Uses the real `WALHostArgumentTransactionOperationRegistry`: reserve Prepared, durably append CommitDecided, close, and reopen the registry.
- Persists the immutable manifest in the file manifest store while leaving both mutation receipts absent.
- Verifies the read-only batch audit returns `ErrHostArgumentTransactionMutationBatchInconsistent`, identifies the reopened CommitDecided state and missing receipts, and does not alter the WAL resolution.
- This confirms that a durable irreversible decision cannot be mistaken for a fully applied batch after process restart. It intentionally does not invent missing receipts or retry Host mutations.
- Code commit: `11c3fed`.
- Validation: not run in this session; no gofmt, unit, race, vet, or platform pass is claimed.
- Remaining gap: operation-level recovery after CommitDecided needs an authoritative Host publication/commit evidence protocol; this test only guarantees fail-closed detection.
