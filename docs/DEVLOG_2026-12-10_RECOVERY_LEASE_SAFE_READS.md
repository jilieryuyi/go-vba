# Recovery lease and epoch counter safe reads

Date: 2026-12-10

## Problem

The operation recovery lease store still used `os.ReadFile` for its durable fencing epoch counter and active lease marker. A final-component symlink could be followed, and a FIFO substituted for either file could block a recovery worker indefinitely.

These files are authoritative ownership state. Treating an arbitrary filesystem entry as a valid counter or lease marker can compromise fencing and recovery liveness.

## Changes

- Added Linux no-follow readers using `O_NOFOLLOW|O_NONBLOCK|O_CLOEXEC`, followed by descriptor-level regular-file validation.
- Added portable readers that compare the inspected entry with the opened descriptor before reading.
- Routed all epoch counter reads through the safe epoch reader, including high-water lookups and increments.
- Routed lease marker reads through the safe marker reader in Acquire conflict handling, Release, verified stale cleanup, active-lease validation, and atomic receipt publication.
- Existing eight-byte big-endian epoch encoding, atomic temp-file replacement, file sync, directory sync, and per-operation cross-process gate remain intact.

## Regression coverage

- Linux rejects symlink and FIFO epoch counters; FIFO rejection does not block.
- Failed epoch acquisition cleans up its provisional lease marker and does not alter the symlink target.
- Linux accepts valid regular epoch counters.
- Portable builds cover regular counters and symlink rejection.
- Linux rejects symlink and FIFO lease markers during Acquire conflict handling and rejects unsafe stale cleanup entries.
- Portable builds cover symlink marker rejection.

## Commits

- `48acaab` — Linux epoch no-follow reader.
- `4dfefd5` — portable epoch reader.
- `b24565f` — route epoch reads through safe opener.
- `b632997` — epoch symlink/FIFO regression tests.
- `9393230` — portable epoch tests.
- `28443f5` — Linux lease-marker no-follow reader.
- `33c8f42` — portable lease-marker reader.
- `5121878` and `3db359e` — route lease-marker reads through safe opener.
- `3fa514e` — Linux unsafe marker tests.
- `02100e8` — portable marker tests.

## Validation

No local Go test result is claimed. GitHub Actions must be checked independently; previous runs failed without downloadable job logs or step details.
