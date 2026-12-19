# 2026-12-19 — Failure-atomic VBA file stream Close contract

## Scope

Clarify the host-provider contract required by the existing VBA file-number and Lock/Unlock retry behavior. This is an LP-05 file-I/O reliability prerequisite, not a claim of complete Close-statement conformance.

## Plan and progress

- [x] Document on `VBAFileStream` that a failed `Close` must leave the stream open and preserve provider-owned resources, including range locks, so the interpreter can safely retain the file number and retry.
- [x] Document that a successful `Close` releases stream resources and locks.
- [x] Reuse the existing `TestCloseFailureRetainsFileAndLockStateForRetry` and `TestCloseAllFilesRetriesFailedCloseWithoutLosingLocks` in `internal/interpreter/builtin_file_io_test.go`; no new test file.
- [x] Add `TestVBACloseStatementCanRetryProviderFailureFromSource` to the existing `internal/interpreter/builtin_file_io_test.go`; it verifies the first VBA `Close #` surfaces the provider error, retains file number 1, and a second `Close #` succeeds.
- [ ] Execute focused Close/Lock/Unlock tests and `go test ./...` on a runner with actionable output.
- [ ] Verify the provider contract against each concrete filesystem/stream adapter and record any adapter that cannot provide failure-atomic Close.

## Status

**In progress.** The interface contract and context-level retry regressions are in place; source-level `Close #` retry coverage is now added. Executable test evidence and concrete-provider audit remain outstanding. CI failures without job steps/logs remain infrastructure evidence only; they do not block subsequent protocol work and are not test passes.

## Commit

- Implementation/documentation commit: `d96000d5006f6c95ea48941ebb1e4f8a2be8d910`. Source-level regression commit: `109ee39a8b4c5b07532618de9d8376c553aef511`.
