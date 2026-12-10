# Staging crash recovery: orphan temporary files

Date: 2026-12-10

## Scope

A process can terminate after creating a private `.govba-stage-*.tmp` file but before atomically publishing the final `<operation-hash>.stage` entry. The existing writer lease deliberately remains as a crash-left marker, and stale cleanup requires explicit external confirmation that the writer has stopped.

## Changes

- Verified stale staging-writer lease cleanup now enumerates and removes orphan temp entries before removing the stale writer marker.
- The marker remains present throughout temp cleanup, preventing another process from acquiring the staging writer lease between cleanup and marker removal.
- Only names matching the private staging-temp prefix/suffix are considered. Published `.stage` payloads and unrelated files are preserved.
- Linux cleanup is anchored to a verified directory descriptor and uses `openat(O_NOFOLLOW|O_NONBLOCK)`, regular-file validation, entry identity recheck, `unlinkat`, and directory `fsync`.
- Non-Linux platforms use a root-identity-checked pathname fallback and sync the directory after cleanup.
- If an unsafe temp entry (such as a symlink or FIFO) is encountered, cleanup fails closed and retains the stale lease marker for operator investigation/retry.

## Regression coverage

- Orphan temp removed after verified stale lease cleanup.
- Unrelated files and already-published payloads remain intact.
- Symlink and FIFO temp entries are rejected on Linux.
- A failed orphan cleanup retains the writer marker.

## Commits

- `8c48761` — Linux directory-handle orphan temp recovery.
- `01bb16a` — portable fallback.
- `169355e` — integrate orphan cleanup before stale lease removal.
- `59bfb7f` — recovery and preservation tests.
- `60ac552` — Linux symlink/FIFO tests.
- `5f487ee` — FIFO test import.

## Validation

No test pass is claimed until a usable CI runner result is available. The repository's recent Actions runs have reported job failures with empty step/log metadata.
