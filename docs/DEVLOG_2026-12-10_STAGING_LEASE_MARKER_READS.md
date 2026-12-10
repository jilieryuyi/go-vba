# Staging writer lease marker read hardening

Date: 2026-12-10

## Problem

The staging payload path had been hardened against symlinks and FIFO blocking, but writer-lease marker inspection still used `os.ReadFile` in several lifecycle paths. Those reads could follow a marker symlink, and opening a FIFO marker for reading could block before cleanup or acquisition could reject it.

## Changes

- Writer lease collision reporting, failed-acquisition rollback, final release, and verified stale-lease cleanup now read markers through the same root-identity-bound reader used for staging payloads.
- On Linux, marker reads therefore use `openat` with `O_NOFOLLOW|O_NONBLOCK` and reject non-regular files after inspecting the opened descriptor.
- Linux marker removal also opens with `O_NONBLOCK`, closing the race where a regular marker could be replaced by a FIFO between the initial safe read and the removal helper's second open.
- Marker removal still compares opened file contents and identity before unlinking.

## Regression coverage

Added Linux tests proving that verified stale cleanup rejects a symlink marker without changing its target, and rejects a FIFO marker without waiting for a writer.

## Commits

- `73454b6` — use root-bound no-follow reads for lease marker lifecycle.
- `cdbe96d` — make Linux marker removal nonblocking for FIFO replacements.
- `3c6a3b8` — add symlink and FIFO lease marker regressions.

## Validation

CI must validate Linux and non-Linux builds. Earlier Actions runs in this repository have reported runner/job failures with no step logs; no test pass is claimed until a usable runner result is available.
