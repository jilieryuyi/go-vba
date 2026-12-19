# Development status — Open Len Boolean coercion (2026-12-20)

- Branch: `main`.
- Test module: `internal/interpreter/builtin_file_io_test.go` (extended in place; no new test file).
- Added `TestOpenRandomLenUsesBooleanLetCoercion`:
  - `True` is coerced to -1 and then rejected by the positive Open Len range check.
  - `False` is coerced to 0 and then rejected by the same range check.
  - Both map to VBA error 5 and fail before the file provider is opened or the file number is registered.
- Protocol mapping: MS-VBAL §5.5.1.2.1 (numeric Let-coercion) and §5.4.5.1 (Open Len Integer range).
- Test status: added, execution pending. Do not count as passing until CI supplies completed steps/logs.
- Commit: `e4961521186cc8d499520c696508f00a8b0e5b56`.
- Next: continue the Open Len type matrix with Null/error precedence only after confirming the exact MS-VBAL conversion/error rule; then move to sequential-mode Len buffer sizing and provider failure atomicity.
