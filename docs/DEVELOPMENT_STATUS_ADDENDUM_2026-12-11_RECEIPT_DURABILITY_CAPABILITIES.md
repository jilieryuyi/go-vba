# Development status addendum — structured receipt durability capabilities

Date: 2026-12-11

## Implemented

The file-backed receipt store now exposes a structured durability snapshot with separate booleans for atomic no-replace publication, staged file-content sync, and directory-entry sync. The API reports zero capabilities for a nil or uninitialized store and delegates the directory-entry flag to the existing platform-aware capability method.

This prevents callers from treating atomic visibility, file-content sync, and directory-entry durability as one undifferentiated guarantee.

## Commits

- `dbbf6f815dd3ac6337bd3885381103ca6a6774d1`
- `9f3ad7b165a213bdb55f39ee400b958d4223d30d`

## Validation

Not run in this session.

## Next

Expose the capability snapshot through operational diagnostics where useful. Investigate native Windows directory durability, but do not report it as supported until implementation and Windows CI verify it.
