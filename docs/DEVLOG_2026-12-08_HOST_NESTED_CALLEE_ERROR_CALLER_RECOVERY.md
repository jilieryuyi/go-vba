# 2026-12-08 — Caller handler recovery of nested callee error across Host transaction

## Scenario

A public VBA procedure is invoked with a transactional Host ByRef argument. The public procedure calls a nested VBA callee. The callee increments the argument and then raises an unknown-identifier runtime error. The caller has an enabled `On Error GoTo` handler, captures `Err.Number` and `Err.Description`, and executes `Resume Next`.

## Regression

Added `TestHostTransactionCallerHandlerCommitsAfterNestedCalleeError` to `internal/interpreter/host_procedure_transaction_error_handler_test.go`.

The test asserts:

- Caller handler receives and captures the nested callee's error.
- `Resume Next` continues at the statement following the failed procedure call.
- Host ByRef value 11 is committed.
- Begin, Commit, and Close each occur exactly once; Rollback does not occur.
- Captured error number is non-zero and description is non-empty.

The test avoids hard-coding the numeric error catalog value; its purpose is to validate propagation and recovery across the Host transaction boundary.

## Commit

- Test: `bed3b9e49b0dd07a92fe66a13f509cdd5d3d5dcd`

## Verification

The test is committed but not executed. Run gofmt, the focused regression, `go test ./...`, `go test -race ./...`, `go vet ./...`, and Windows/amd64 validation on an actionable runner. No pass is claimed.
