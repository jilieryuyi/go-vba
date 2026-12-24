# Development Plan

## Current task: Scripting.Dictionary.Remove backing-array cleanup

- [x] Inspect the failing test and the current Dictionary implementation on `main`.
- [ ] Fix removal compaction so the vacated final slot is cleared without indexing beyond the slice capacity.
- [ ] Keep regression coverage in `internal/runtime/dictionary_test.go` alongside the existing Dictionary tests.
- [ ] Review the resulting diff and record verification status.

Progress: 1/4 completed (25%). CI results are intentionally ignored; verification is limited to source-level review unless a local test runner is available.
