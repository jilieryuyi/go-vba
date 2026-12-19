# 2026-12-19 — Source-level Lock/Unlock range provider failure retries

## Scope

LP-05 file-I/O protocol checkpoint. This adds language-statement-path coverage for provider failures on single-range Lock and Unlock. It does not establish complete file-lock conformance or concrete provider behavior.

## Progress

- [x] Inject a provider Lock failure after source-level Open; verify source-level `Lock #` propagates it and publishes no provider/interpreter lock state.
- [x] Restore the provider and retry `Lock #`; verify the exact range is published.
- [x] Inject a provider single-range Unlock failure after source-level Lock; verify source-level `Unlock #` propagates it without dropping either lock state.
- [x] Restore the provider and retry ranged `Unlock #`; verify both lock sets are empty.
- [x] Keep tests in `internal/interpreter/builtin_file_io_test.go`; no new test file.
- [ ] Execute focused tests and `go test ./...` with actionable runner logs.

## Status

Implemented and committed. Runtime execution remains unverified. CI failures without actionable job logs do not block protocol work and are not counted as passing tests.
