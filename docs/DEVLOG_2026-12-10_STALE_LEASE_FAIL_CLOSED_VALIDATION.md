# Stale recovery lease cleanup: fail-closed marker validation

Date: 2026-12-10

This increment corrects the lease test import block and tightens stale-marker validation.

## Changes

- The recovery lease test now has a valid Go import block (the previous edit had accidentally inserted a literal escaped newline).
- Stale cleanup now uses a strict JSON decoder with unknown-field rejection and rejects trailing data.
- Cleanup requires a supported marker version and exact operation identity, non-empty owner token, and a non-zero epoch for version 2.
- Malformed or truncated markers are no longer treated as reclaimable merely because the caller supplied a non-empty verification string.
- Regression coverage verifies malformed, foreign-identity, and trailing-data markers remain untouched and do not produce audit records.

## Deliberate safety boundary

A process crash during initial marker publication can leave a truncated marker. This version deliberately fails closed rather than deleting a marker whose owner identity cannot be authenticated. Such a marker requires out-of-band/manual recovery.

The separate read-then-remove race remains an open item: strict parsing does not make cleanup compare-and-delete atomic against another process replacing the marker. A future change must serialize Acquire and administrative cleanup through a common cross-process primitive (or move the lease store to a transactional database) before claiming race-free cleanup. Do not treat the current filesystem lease implementation as a production multi-host lock service.
