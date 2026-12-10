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
