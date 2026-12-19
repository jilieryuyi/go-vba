# 2026-12-19 — Failure-atomic VBA file stream Close contract

## Scope

Clarify the host-provider contract required by the existing VBA file-number and Lock/Unlock retry behavior. This is an LP-05 file-I/O reliability prerequisite, not a claim of complete Close-statement conformance.

## Plan and progress

- [x] Document on `VBAFileStream` that a failed `Close` must leave the stream open and preserve provider-owned resources, including range locks, so the interpreter can safely retain the file number and retry.
- [x] Document that a successful `Close` releases stream resources and locks.
- [x] Reuse the existing `TestCloseFailureRetainsFileAndLockStateForRetry` and `TestCloseAllFilesRetriesFailedCloseWithoutLosingLocks` in `internal/interpreter/builtin_file_io_test.go`; no new test file.
- [ ] Add source-level `Close #` coverage with an injected fail-once provider, proving the VBA statement surfaces the first host error and a subsequent Close succeeds without losing the file number.
- [ ] Execute focused Close/Lock/Unlock tests and `go test ./...` on a runner with actionable output.
- [ ] Verify the provider contract against each concrete filesystem/stream adapter and record any adapter that cannot provide failure-atomic Close.

## Status

**In progress.** The interface contract is now explicit and the existing context-level regression tests exercise retry bookkeeping. Source-level statement coverage and executable test evidence remain outstanding. CI failures without job steps/logs remain infrastructure evidence only; they do not block subsequent protocol work and are not test passes.

## Commit

- Implementation/documentation commit: `d96000d5006f6c95ea48941ebb1e4f8a2be8d910`.
