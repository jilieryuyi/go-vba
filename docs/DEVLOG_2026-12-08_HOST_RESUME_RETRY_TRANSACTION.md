# 2026-12-08 — Resume retry within Host ByRef transaction

## Scenario

A public VBA procedure receives a Host-backed ByRef scalar. It increments the value, then encounters division by zero. The active error handler repairs the divisor and executes bare `Resume`.

## Regression

Added `TestHostTransactionCommitsAfterResumeRetriesOnlyFailingStatement`.

The test verifies:

- The failed division statement is retried after the handler repairs the divisor.
- The preceding ByRef increment is not replayed: Host value is 11, not 12.
- The quotient is 5.
- The Host transaction commits exactly once; no rollback occurs.
- The handler is inactive after successful retry.

## Commit and verification

- Test commit: `1de39cb43b5cafaa6185bf080494ee72660272e6`.
- The test has not been executed; no pass is claimed.
- Required validation: gofmt, focused test, `go test ./...`, `go test -race ./...`, `go vet ./...`, and Windows/amd64.
