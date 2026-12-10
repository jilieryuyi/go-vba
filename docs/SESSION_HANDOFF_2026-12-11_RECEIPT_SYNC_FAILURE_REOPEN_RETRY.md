# Session handoff — receipt sync failure reopen retry

Date: 2026-12-11

## Latest completed work

- Added `TestFileRecoveryLeaseFencedReceiptJournalReopenRetriesDirectorySyncWithoutDuplicateVersion`.
- Test path: `host_argument_transaction_mutation_batch_recovery_receipt_publication_test.go`.
- It injects a post-link directory-sync failure for Applied, opens a new journal handle, verifies the published frame, retries the same receipt through the reopened handle under the same active lease, and checks there are exactly two journal versions.
- Commit: `4b33112e84695a9fc057fd0b6f43365fd92567af`.
- Validation was not run; do not claim tests pass.

## Important implementation boundary

The test demonstrates retryable directory-sync completion and no duplicate logical journal version. It does not prove actual power-loss persistence after the first failed sync. The retry is performed while the original fencing lease is still active.

## Next task

Audit directory sync support for receipt journals and lease markers across platforms:

1. Inspect `syncHostArgumentTransactionReceiptDirectory` and the recovery lease store's `DirectorySyncSupported` capability.
2. Expose a matching receipt-store capability method so applications can tell whether directory-entry fsync is implemented.
3. Keep atomic no-replace visibility guarantees distinct from power-loss durability guarantees.
4. Add tests for the capability on supported and fallback platforms.
5. Update docs to state the weaker guarantee on platforms where directory fsync is unavailable.

Do not silently claim that a successful no-op sync is equivalent to a directory fsync.
