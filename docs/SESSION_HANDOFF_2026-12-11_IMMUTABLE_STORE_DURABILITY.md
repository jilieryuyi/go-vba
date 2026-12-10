# Session handoff — immutable store durability

Date: 2026-12-11

## Latest changes

- Added durability capability structs and methods for immutable mutation manifests and Host commit evidence.
- Added `InspectHostArgumentTransactionDurabilityWithStores` to report Receipt Journal, Recovery Lease, optional WAL, Manifest, and Commit Evidence.
- Unified the directory-sync support predicate across receipt-backed immutable stores.
- The extended inspection is read-only and performs no filesystem I/O.
- Commits: capability methods `f561106e57598c92a78d3fbaa10a79ebaf588d91`, `4d611ea7f7611347e7434f3e0151ebab6f004046`; shared predicate `178a2b5c449cddaa84bdb7666415f2cec7aeb4cf`; diagnostics `1637f531e3b159e0087cb34abe73f068033af91b`; tests `ce59f4decf7e04da9986e72c2c8801fd02cb0749`.
- Validation has not been run.

## Next

1. Distinguish configured, open/closed, and implementation-capability state.
2. Review behavior when the backing directory is externally removed after open.
3. Add explicit platform-specific capability tests.
4. Run formatting, compilation, full tests, race, vet, and cross-platform builds.


## Configured-state semantics regression

- Added `TestDurabilityInspectionKeepsConfiguredCapabilitiesAfterBackingRootsDisappear`.
- The test captures diagnostics for Receipt Journal, Recovery Lease, immutable Manifest, and Host Commit Evidence stores, removes their backing directories, and verifies that configured flags and implementation-capability fields remain stable.
- This is intentional: the diagnostics API performs no filesystem I/O. Configured state is not a live availability probe, and capability flags are not a durability guarantee for a particular filesystem.
- Commit: `519dbc0ee58e0f3110afdbfc159f1fdb5e134d45` (test); `4713647e3978602bd80e1db7618d1e2a44c28ccd` (devlog).
- Validation not run; no test pass is claimed.
- Next: add build-tagged Unix / !unix directory-sync capability assertions.


## Platform-specific WAL directory-sync capability tests

- Added `host_argument_transaction_registry_wal_dirsync_unix_test.go` with a Unix build-tagged assertion that directory fsync is advertised, the directory Sync operation succeeds on the test filesystem, and WAL diagnostics expose the matching capability/mode.
- Added `host_argument_transaction_registry_wal_dirsync_other_test.go` with a `!unix` build-tagged assertion that the portable fallback does not advertise directory fsync and WAL diagnostics report the matching unsupported mode.
- Commits: Unix test `565c65f241e32442f3ef081682e4685049b92a2d`; !unix test `a25885a2c8fafb3d82a0b6bb772afcd0f6e09820`.
- Validation: workflow run status is checked separately; no passing test is claimed while jobs expose no steps or logs.
- Next: inspect whether receipt, lease, manifest, and evidence capability helpers use the same platform predicate on every supported GOOS; retain separate flags if their actual OS operations differ.
