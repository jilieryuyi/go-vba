# Development status addendum — immutable store directory-sync mode

Date: 2026-12-11

## Implemented

Extended the explicit directory-sync capability mode to the two immutable stores:

- `HostArgumentTransactionMutationBatchManifestDurability`
- `HostArgumentTransactionCommitEvidenceDurability`

Both now report `DirectorySyncMode` alongside `DirectoryEntrySync`, using the same supported/unsupported enum as the WAL, receipt journal, and recovery lease store.

Updated the immutable-store durability test to assert that the boolean and enum agree. This closes a diagnostics inconsistency: all five persistence components now expose the same platform directory-sync distinction.

The mode remains an implementation capability report. It does not claim that a filesystem, controller, virtualized disk, or physical device honors flushes end-to-end.

## Commits

- `652e57b` — manifest capability mode.
- `0a825b5` — commit-evidence capability mode.
- `9739a6f` — immutable-store capability consistency tests.

## Validation

No local Go toolchain was available through the repository connector. GitHub Actions status must be checked separately; a commit or workflow creation is not a test pass.

## Next

1. Add one aggregate invariant test covering all five persistence stores.
2. Verify platform-specific implementations under Linux and Windows.
3. Continue crash/reopen testing for publication followed by directory-sync failure.
