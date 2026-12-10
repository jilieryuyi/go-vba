# Session handoff — combined durability diagnostics

Date: 2026-12-11

## Latest changes

- Added `HostArgumentTransactionDurabilityCapabilities`.
- Added `InspectHostArgumentTransactionDurability(receiptStore, leaseStore)`.
- Snapshot captures receipt and lease capabilities plus independent configured flags.
- The inspection performs no filesystem I/O; nil/unopened stores are reported as unconfigured.
- Commits: implementation `89d0ebf041701d85c3792a4daf2cd2e8a31f4b76`; tests `9ee1a32b650b3ca271d478571542016f3640e0f8`.
- Validation has not been run.

## Next

1. Inspect the existing Host Adapter diagnostics surface and add the snapshot without coupling it to transaction execution.
2. Add Windows-specific verification for the current weaker directory-entry durability behavior.
3. Run gofmt, focused tests, full suite, race, vet, and cross-platform builds when a runner is available.
4. Do not describe implementation capability flags as verified hardware durability.
