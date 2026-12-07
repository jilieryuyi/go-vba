# 2026-12-08 — Unhandled nested handler failure and Host rollback

## Scenario

The nested callee activates `On Error GoTo Handler`, mutates a Host-backed ByRef value, and raises a runtime error. While executing its active handler, it raises a second error. Unlike the companion recovery test, the caller has no active error handler.

## Regression

Added `TestHostTransactionRollsBackWhenNestedCalleeHandlerErrorIsUnhandled` to `internal/interpreter/host_procedure_transaction_error_handler_test.go`.

The test asserts:

- The second error propagates out of the public invocation.
- The caller does not execute statements after the failed procedure call.
- Host ByRef value remains at its original value 10.
- Transaction lifecycle is Begin/Rollback/Close exactly once, with no Commit.

## Commit and verification

- Test commit: `89d2629e790948f8acc12b633d71e539ad40173a`.
- Tests have not been executed; no pass is claimed.
- Required validation: gofmt, focused tests, `go test ./...`, `go test -race ./...`, `go vet ./...`, and Windows/amd64.
