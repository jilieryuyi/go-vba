# Session handoff — WAL durability diagnostics

Date: 2026-12-11

## Latest changes

- Added `HostArgumentTransactionRegistryWALDurability`.
- Added `HostArgumentTransactionRegistryWAL.DurabilityCapabilities()`.
- Extended `HostArgumentTransactionDurabilityCapabilities` with WAL configured state and WAL capability fields.
- Extended `InspectHostArgumentTransactionDurability(receiptStore, leaseStore, walRegistry...)` using an optional variadic WAL argument, preserving existing two-argument callers.
- WAL directory sync describes checkpoint publication/removal only; ordinary append durability comes from syncing the WAL file.
- Commits: API `a89aff0953572525ae792e6aa5c69cd8bebd5995`; snapshot `bf6ea5539d6537a452c82ba5da450b989915433e`; tests `e33ff9ad4e75a4936da79f0d4969a46fcc2f6f04`.
- Validation has not been run.

## Next

1. Review configured versus closed handle semantics.
2. Add tests for Unix directory-sync and !unix fallback capability reporting.
3. Integrate this diagnostic snapshot only into existing diagnostic surfaces.
4. Run gofmt, focused/full tests, race, vet, and cross-platform builds when available.
