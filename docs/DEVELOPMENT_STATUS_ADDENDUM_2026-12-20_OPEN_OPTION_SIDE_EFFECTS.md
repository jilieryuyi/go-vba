# Development status — Open option validation side effects (2026-12-20)

- Added `TestOpenRejectsInvalidModeAccessAndLockBeforeProviderOpen` to `internal/interpreter/builtin_file_io_test.go`.
- Cases include out-of-range mode/lock values and incompatible Input/Output/Append access modes.
- Each case asserts `ErrBadFileMode`, zero provider OpenFile calls, and no registered handle.
- This is direct API validation coverage. Source-level Open statement expression evaluation and normative error precedence remain pending.
- Test commit: `6187248c31d885b868d89db66e9a5dcf213c1cb9`.
- CI runs remain queued in recent observations; no test pass is claimed.
