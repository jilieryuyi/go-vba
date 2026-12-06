# 2026-12-07 — WAL current-state projection

## Changes

- Added `HostArgumentTransactionRegistryWAL.CurrentRecords()`, which validates the journal history and returns only the latest record for each domain/operation key, using the deterministic compact baseline builder.
- Updated the WAL-backed operation Registry refresh path to rebuild its lookup index from current records rather than iterating every historical event itself.
- Added an explicit sequence-exhaustion guard before assigning the next WAL event sequence, preventing uint64 wraparound.
- Added a regression test proving that multiple transitions for one operation project to its latest state while a second operation remains present.

## Compatibility and scope

`Entries()` continues to expose the ordered event history and the on-disk Checkpoint format remains v1. This change prepares the Registry adapter to consume a compact baseline, but does not yet persist or restore snapshot v2. It intentionally does not fabricate historical events from compact state.

## Validation

GitHub Actions for the latest commits have not produced usable step records. The Go test job is reported as failed with no step details; the Windows job remains queued. No passing test, race, vet, or formatting result is claimed.
