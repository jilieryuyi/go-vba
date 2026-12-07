# 2026-12-08 — nested Callee Resume isolation

## Scenario

A Caller has an enabled GoTo handler and invokes a Callee with a Host-backed ByRef argument. The Callee increments the argument, fails a division, repairs the divisor in its own handler, and uses bare `Resume` to retry. After returning, the Caller continues and raises a distinct error that must be handled by the Caller's own handler.

## Regression

Added `TestHostTransactionNestedCalleeResumeKeepsCallerHandlerAndContinuation`.

The test checks that the retry computes quotient 5, the Caller continuation runs, the Caller catches Err.Number 723, and the completed ByRef increment is not replayed (Host value remains 11). The transaction must Commit once without Rollback, and handler-active state must not leak.

## Commit and verification

- Test commit: `9ed0708668ac034917a701aededbf1b38125232f`.
- Test has not been executed; no pass is claimed.
- Required validation: gofmt, focused test, `go test ./...`, `go test -race ./...`, `go vet ./...`, and Windows/amd64.
