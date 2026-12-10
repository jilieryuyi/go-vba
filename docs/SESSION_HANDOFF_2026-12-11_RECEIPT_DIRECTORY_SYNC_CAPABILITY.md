# Session handoff — receipt directory-sync capability

Date: 2026-12-11

## Completed

- Added `FileHostArgumentTransactionMutationReceiptStore.DirectorySyncSupported()`.
- Added platform-aware coverage for nil receiver and Windows versus non-Windows implementation.
- Commits: `f891e6097c48f6507ac9d809ae0893a705ee5aa8`, `b7c2dea5fabd93bbd520f6c4d39c88491a920883`.
- Directory-sync failure/reopen/retry coverage is in `host_argument_transaction_mutation_batch_recovery_receipt_publication_test.go` (commit `4b33112e84695a9fc057fd0b6f43365fd92567af`).
- Validation remains pending.

## Guarantee distinction

- Atomic no-replace link publication provides atomic visibility of a complete receipt frame.
- Directory fsync is the separate durability step for the directory entry.
- `DirectorySyncSupported()` reports whether the current implementation attempts that step; it cannot guarantee the filesystem will honor it.
- Windows currently uses a no-op directory sync fallback. Do not claim power-loss durability there.

## Next

1. Decide whether Windows should gain a native directory durability implementation or retain a documented weaker guarantee.
2. Add a stable durability-mode API/documentation for applications, distinguishing atomic visibility, file-content sync, and directory-entry sync.
3. Audit recovery lease and receipt journal capability naming for consistent semantics.
4. Run Go 1.23 formatting, tests, race, vet, and cross-platform build matrix when a functioning runner is available.
