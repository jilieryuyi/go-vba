# 2026-12-19 — Source-level Unlock # provider failure retry

## Scope

LP-05 file-I/O protocol checkpoint. This regression verifies the language statement path and the provider/interpreter lock-state boundary when an all-range unlock fails. It does not claim complete Lock/Unlock conformance or validate every concrete provider.

## Plan and progress

- [x] Open a Binary file through VBA source and acquire two independent ranges through `Lock #`.
- [x] Inject a provider `UnlockAllFileRanges` error and execute source-level `Unlock #`.
- [x] Verify the error propagates and both provider locks and interpreter lock bookkeeping remain unchanged.
- [x] Restore the provider and retry source-level `Unlock #`; verify all locks are released.
- [x] Close the recovered file through source-level `Close #`.
- [x] Keep the regression in `internal/interpreter/builtin_file_io_test.go`; no new test file.
- [ ] Execute focused tests and `go test ./...` on a runner with actionable output.
- [ ] Audit concrete provider implementations against the failure-atomic `VBAFileRangeLocking` contract.

## Status

Implemented in source and regression test; runtime execution remains unverified. CI failures without job steps/logs remain infrastructure evidence only, do not block further protocol work, and are not test passes.
