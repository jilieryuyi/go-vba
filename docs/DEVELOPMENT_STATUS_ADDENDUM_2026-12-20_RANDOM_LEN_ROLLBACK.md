# Development status — Random Open Len rollback (2026-12-20)

- Added `TestRandomOpenInvalidLenClosesStreamAndReleasesFileNumber` to the consolidated `internal/interpreter/builtin_file_io_test.go`.
- Executes source-level Random Open with Len 32768 and verifies the provider-created stream is closed after Len validation fails.
- Verifies no file handle remains registered and the same file number can be reused by a valid Input Open.
- This closes a gap in the previous Random Len test, which asserted only that the handle was absent.
- Test commit: `be22a4d6fd04c8202f88af2288a4038a1febf0ce`.
- CI result is pending; no pass is claimed.
