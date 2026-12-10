# WAL durability diagnostics

Date: 2026-12-11

## Change

Extended transaction durability diagnostics to include the append-only operation registry WAL.

Added `HostArgumentTransactionRegistryWALDurability` and `HostArgumentTransactionRegistryWAL.DurabilityCapabilities()`, reporting:

- `AppendOnlyJournal`: the store is an append-only journal.
- `FileContentSync`: append frames are synced before successful publication to callers.
- `DirectoryEntrySync`: the build attempts directory sync for checkpoint snapshot publication/removal.

Important boundary: the directory-sync flag concerns WAL checkpoint namespace changes, not ordinary append operations. The WAL's ordinary append path syncs the journal file. Platforms using the !unix fallback report directory-entry sync as unavailable.

Extended `InspectHostArgumentTransactionDurability` with an optional WAL registry argument. Existing two-argument call sites remain source-compatible. The snapshot remains read-only and performs no filesystem I/O.

## Commits

- WAL capability API: `a89aff0953572525ae792e6aa5c69cd8bebd5995`
- Combined snapshot extension: `bf6ea5539d6537a452c82ba5da450b989915433e`
- Tests: `e33ff9ad4e75a4936da79f0d4969a46fcc2f6f04`

## Validation

Not run in this session. No formatting, compilation, unit, race, vet, or cross-platform pass is claimed.

## Next

Review the combined diagnostics API for configuration lifecycle and closed-handle semantics. Then add a platform matrix for Unix directory fsync versus the !unix fallback and ensure the diagnostics clearly distinguish journal append durability from checkpoint directory durability.
