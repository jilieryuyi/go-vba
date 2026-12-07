# 2026-12-08 — Error raised inside nested callee handler

## Scenario

A nested VBA callee enables `On Error GoTo Handler`, mutates a Host-backed ByRef argument, and raises a runtime error. While executing its active handler, it raises a second runtime error. The caller has its own active handler and should receive the second error, capture Err metadata, and continue with `Resume Next`.

## Regression

Added `TestHostTransactionCallerHandlerReceivesErrorRaisedInsideCalleeHandler` to `internal/interpreter/host_procedure_transaction_error_handler_test.go`.

The test asserts:

- The caller handler recovers the error raised inside the callee's active handler.
- `Resume Next` continues after the nested procedure call.
- Host ByRef value 11 is committed.
- Begin, Commit, and Close each occur once; Rollback does not occur.
- Err.Number is non-zero and Err.Description is non-empty.

## Commit and verification

- Test commit: `3f5a8b9446cdf6ccfd405c8afa16fcf57dd321d0`.
- GitHub Actions lookup for the push returned no workflow runs. The test has not been executed; no pass is claimed.
- Required: gofmt, focused test, `go test ./...`, `go test -race ./...`, `go vet ./...`, and Windows/amd64 validation.
