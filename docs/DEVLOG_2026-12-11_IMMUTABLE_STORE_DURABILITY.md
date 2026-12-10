# Immutable store durability capabilities

Date: 2026-12-11

## Change

Extended implementation-level durability reporting to the immutable mutation manifest and Host commit-evidence stores.

Added:
- `HostArgumentTransactionMutationBatchManifestDurability`
- `HostArgumentTransactionCommitEvidenceDurability`
- `DurabilityCapabilities()` methods on both file-backed stores
- `InspectHostArgumentTransactionDurabilityWithStores(...)`, which combines the existing Receipt Journal, Recovery Lease, and optional WAL snapshot with manifest and commit-evidence capabilities.

Both immutable stores report no-replace publication, staged file-content sync, and platform-aware directory-entry sync separately. A shared helper now owns the receipt-directory sync capability predicate, avoiding drift between stores.

The extended inspection is read-only and performs no filesystem I/O. Capability fields remain implementation indicators, not verified power-loss guarantees.

## Commits

- Manifest and evidence capability methods: `f561106e57598c92a78d3fbaa10a79ebaf588d91`, `4d611ea7f7611347e7434f3e0151ebab6f004046`
- Shared platform capability predicate and call sites: `178a2b5c449cddaa84bdb7666415f2cec7aeb4cf`, `3e5feb02917554fb4b045ceb257bfc6ed22a5bfe`, `41cc71ba3aee45b83fc7759b5b68c1df530148c5`
- Extended diagnostics: `1637f531e3b159e0087cb34abe73f068033af91b`
- Tests: `ce59f4decf7e04da9986e72c2c8801fd02cb0749`

## Validation

Not run in this session. No gofmt, compile, unit, race, vet, or cross-platform pass is claimed.

## Next

Review capability reporting for closed WAL handles and stores whose directories were removed after opening. Add operational state separately from configuration/capability, then run the complete supported platform matrix.
