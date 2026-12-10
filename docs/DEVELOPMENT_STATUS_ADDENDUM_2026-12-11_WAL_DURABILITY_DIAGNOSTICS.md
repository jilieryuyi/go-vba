# Development status addendum — WAL durability diagnostics

Date: 2026-12-11

## Implemented

The WAL now exposes a separate durability capability type appropriate to an append-only journal. The combined transaction diagnostic snapshot can optionally include the WAL registry alongside Receipt Journal and Recovery Lease.

The WAL reports append-only journal semantics, file-content sync, and checkpoint directory-entry sync separately. The directory-entry flag is specifically about checkpoint namespace operations; it is not a claim that every append needs or performs a directory fsync.

## Commits

- `a89aff0953572525ae792e6aa5c69cd8bebd5995`
- `bf6ea5539d6537a452c82ba5da450b989915433e`
- `e33ff9ad4e75a4936da79f0d4969a46fcc2f6f04`

## Validation

Not run in this session.

## Next

Audit closed WAL registry behavior and capability reporting, add explicit platform fallback tests, and run formatting plus Go test/build matrices when a runner is available.
