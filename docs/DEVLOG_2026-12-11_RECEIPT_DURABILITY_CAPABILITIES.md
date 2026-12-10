# Structured receipt durability capabilities

Date: 2026-12-11

## Change

Added `HostArgumentTransactionMutationReceiptDurability` and `FileHostArgumentTransactionMutationReceiptStore.DurabilityCapabilities()`.

The capability snapshot separates three distinct implementation properties:

- `AtomicNoReplacePublication`: receipt versions are published using no-replace hard links.
- `FileContentSync`: staged receipt bytes are synced before publication.
- `DirectoryEntrySync`: the implementation attempts to sync the containing directory after publication.

A nil or uninitialized store reports zero capabilities. Directory-entry support follows the existing platform-specific implementation and is false on Windows while the current helper remains a no-op.

These are implementation capability indicators, not end-to-end power-loss guarantees. Filesystems, mount options, storage devices, controllers, and virtualized environments can affect the actual durability boundary.

## Commits

- Capability API: `dbbf6f815dd3ac6337bd3885381103ca6a6774d1`
- Tests: `9f3ad7b165a213bdb55f39ee400b958d4223d30d`

## Validation

Not run in this session. No formatting, compile, unit, race, vet, or platform pass is claimed.

## Next

Use the structured capability snapshot in adapter diagnostics and documentation. Then investigate whether a reliable Windows directory-entry flush can be implemented using supported native APIs; retain the weaker explicit capability until verified on Windows CI and real filesystems.
