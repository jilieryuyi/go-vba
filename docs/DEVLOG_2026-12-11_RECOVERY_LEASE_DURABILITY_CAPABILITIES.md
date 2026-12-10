# Recovery lease durability capabilities

Date: 2026-12-11

## Change

Added `HostArgumentTransactionMutationBatchRecoveryLeaseDurability` and `FileHostArgumentTransactionMutationBatchRecoveryLeaseStore.DurabilityCapabilities()`.

The lease store now reports the same three persistence dimensions as the receipt journal:

- `AtomicNoReplacePublication`: lease ownership markers use no-replace hard-link publication.
- `FileContentSync`: lease marker and fencing-epoch data are synced before publication.
- `DirectoryEntrySync`: the implementation attempts to sync the containing directory after entry changes.

Nil and unopened stores report zero capabilities. Directory-entry support follows the existing WAL snapshot directory-sync implementation; a false value explicitly indicates the weaker platform fallback.

These are implementation-level indicators only. They do not prove that a filesystem, network mount, storage controller, or power-loss scenario honors the requested durability operations.

## Commits

- Lease capability API: `ccb5345c18394c2bf237886c753ada587936c712`
- Tests: `abaecdeff2cd88036d811d82a405febde08cc176`

## Validation

Not run in this session. No formatting, compilation, unit, race, vet, or cross-platform success is claimed.

## Next

Introduce a shared read-only durability snapshot for adapter diagnostics, avoiding duplicated platform interpretation. Preserve the source-specific APIs and keep the capability-vs-guarantee distinction explicit.
