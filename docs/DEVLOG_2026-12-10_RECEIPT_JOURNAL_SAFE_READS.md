# Mutation receipt journal safe reads

Date: 2026-12-10

## Problem

The file-backed mutation receipt journal used atomic no-replace publication and checksummed version envelopes, but journal replay and concurrent-publication conflict handling still used `os.ReadFile`. Those reads followed symbolic links and could block when a journal entry was replaced with a FIFO.

## Changes

- Added a platform-specific receipt journal reader.
- Linux opens the final path component with `O_NOFOLLOW|O_NONBLOCK|O_CLOEXEC`, validates the opened descriptor is a regular file, and reads from that descriptor.
- Non-Linux platforms reject non-regular entries with `Lstat`, then compare the opened descriptor identity against the inspected entry before reading.
- Journal replay and the concurrent no-replace publication path both use the safe reader.
- Existing checksum, strict JSON, sequence continuity, and transition validation remain unchanged.

## Regression coverage

- Linux symlink receipt entries are rejected without modifying the target.
- Linux FIFO receipt entries are rejected without blocking.
- Portable regular-file reads succeed and symlink entries fail closed.

## Commits

- `1978221` — Linux no-follow receipt reader.
- `f84e778` — portable receipt reader.
- `87c9a97` — route journal reads through safe opener.
- `d3b55f8` — Linux symlink/FIFO regression tests.
- `f4b083c` — portable reader tests.

## Validation

No local Go test result is claimed. CI status must be inspected independently; previous Actions runs frequently failed without job-step logs.
