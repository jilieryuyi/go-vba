# Atomic recovery lease marker publication

Date: 2026-12-10

## Problem

The file-backed recovery lease store previously created the final `.recovery-lock` marker with `O_EXCL` and then wrote the JSON ownership record into that visible file. A process crash during the write could leave an empty or truncated marker. Future owners correctly refused to take over an unreadable marker, but verified stale cleanup also rejected malformed records, creating a permanent recovery dead end.

## Changes

- Allocate the monotonic fencing epoch before exposing the final marker. A crash may consume an epoch, but cannot publish partial ownership metadata.
- Serialize the complete lease record into a private, operation-scoped temporary file.
- Set mode 0600, write all bytes, fsync, and close the temporary file before publication.
- Publish the complete record with `os.Link(temp, final)`, which provides no-replace semantics; the final path is never opened for incremental writing.
- Keep the complete marker if directory fsync reports an ambiguous error. Removing it in that situation could erase a publication that reached durable storage.
- Clean abandoned temporary files for this operation while holding its cross-process recovery gate. Only regular files with the operation-specific prefix are removed; symlink/FIFO/device entries fail closed.
- Check for an existing marker before allocating a new epoch. A rejected contender must not advance the high-water mark and fence the active owner.

## Regression coverage

- A complete published marker decodes and matches the acquired lease's operation identity and epoch.
- Abandoned regular temp files for the operation are removed; unrelated operation temp files are preserved.
- Linux rejects symlink and FIFO orphan temps without blocking or creating a lease marker.
- Competing Acquire leaves the active owner's epoch unchanged; the next successful owner receives the next consecutive epoch.

## Commits

- `9313204` — publish complete recovery lease marker atomically.
- `16559ec` — recover operation-scoped orphan publication temps.
- `cabda5d` — verify complete marker publication and temp cleanup.
- `c301d71` — reject unsafe orphan temp entries on Linux.
- `2d5ec5e` — do not fence active owner on rejected Acquire.
- `bd0f818` — assert rejected Acquire preserves high-water epoch.
- `8194d89` — import cleanup matcher dependency.

## Validation

GitHub Actions results must be checked independently. No local Go test result is claimed.
