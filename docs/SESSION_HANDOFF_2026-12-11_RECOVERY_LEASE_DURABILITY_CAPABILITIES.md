# Session handoff — recovery lease durability capabilities

Date: 2026-12-11

## Latest changes

- Added `HostArgumentTransactionMutationBatchRecoveryLeaseDurability`.
- Added `FileHostArgumentTransactionMutationBatchRecoveryLeaseStore.DurabilityCapabilities()`.
- The API reports atomic no-replace publication, marker/epoch file-content sync, and directory-entry sync independently.
- Nil and unopened stores report zero capabilities.
- Commits: API `ccb5345c18394c2bf237886c753ada587936c712`; tests `abaecdeff2cd88036d811d82a405febde08cc176`.
- Validation has not been run.

## Consistency

Receipt Journal and Recovery Lease now report the same three dimensions. The directory-entry flag remains an implementation-level signal; it is not proof of end-to-end power-loss durability.

## Next

1. Add a shared immutable adapter diagnostic snapshot for both stores.
2. Preserve each store's source-specific capability methods.
3. Investigate native Windows directory-entry durability without changing the reported capability until implementation and Windows CI verify it.
4. Run formatting, focused tests, full tests, race, vet, and cross-platform builds when a functioning runner is available.
