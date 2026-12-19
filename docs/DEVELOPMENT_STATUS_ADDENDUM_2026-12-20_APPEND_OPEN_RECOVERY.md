# Development status — Append Open failure recovery (2026-12-20)

- Added `TestAppendOpenFailureLeavesFileNumberReusable` to the existing `internal/interpreter/builtin_file_io_test.go`.
- Injects a provider SeekEnd failure during Append Open, asserts the stream is not registered, then replaces the provider and successfully opens a different file using the same VBA file number.
- Existing tests already cover stream closure on multiple Append initialization failures; this addition checks recovery/reuse explicitly.
- Source-level Open Len failure semantics remain under investigation.
- Test commit: `47743831da178047d0ebe574581217c1079ddc19`.
- CI has not yet reported an executed result for this change.
