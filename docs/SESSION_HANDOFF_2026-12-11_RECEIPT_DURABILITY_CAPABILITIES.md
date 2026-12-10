# Session handoff — structured receipt durability capabilities

Date: 2026-12-11

## Latest changes

- Added `HostArgumentTransactionMutationReceiptDurability`.
- Added `FileHostArgumentTransactionMutationReceiptStore.DurabilityCapabilities()`.
- Capability fields separate atomic no-replace publication, staged file-content sync, and directory-entry sync.
- Added coverage for normal and nil stores.
- Commits: `dbbf6f815dd3ac6337bd3885381103ca6a6774d1`, `9f3ad7b165a213bdb55f39ee400b958d4223d30d`.
- Validation has not been run.

## Guarantee boundary

The capability snapshot describes what the implementation attempts. It does not certify filesystem, storage-controller, or power-loss behavior. Windows currently reports directory-entry sync unavailable because its receipt-directory helper remains a no-op.

## Next work

1. Add a stable diagnostic representation for this capability snapshot at the Host Adapter boundary.
2. Audit equivalent recovery-lease durability reporting and align terminology.
3. Research a Windows native directory flush implementation; keep the capability false until supported by implementation and CI evidence.
4. Add Windows CI coverage for actual directory-sync behavior and failure propagation.
5. Run gofmt, Go 1.23 tests, race, vet, and platform builds when a functioning runner is available.
