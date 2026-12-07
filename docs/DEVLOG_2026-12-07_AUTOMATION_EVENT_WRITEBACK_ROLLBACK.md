# Automation event ByRef write-back rollback coverage

Date: 2026-12-07

## Scope

This continuation adds regression coverage for the existing multi-location Automation event write-back rollback path.

## Verified behavior encoded by tests

- If a later ByRef write fails, rollback includes the reference whose Write returned the error. This matters because an adapter may have partially changed storage before returning an error.
- Previously written locations are restored in reverse write order.
- Rollback errors are not discarded: the returned error contains both the original write-back failure and an explicit `rollback incomplete` error with the failing parameter context.

## Regression tests

- `TestAutomationEventWriteBackRollsBackFailedAndPriorWritesInReverseOrder`
- `TestAutomationEventWriteBackReportsRollbackFailure`

The tests use a shared write log to assert the exact sequence, including the failed target's restoration attempt.

## Important limitation

This change does not introduce a persistent retry registry for a host reference whose rollback itself fails. The runtime reports that incomplete rollback to the event source; a future design must define ownership and lifetime for retrying that external storage obligation without retaining an unbounded or already-disposed host reference.

## Verification

No Go command was executed in this session. Run:

```sh
gofmt -w internal/interpreter/automation_event_identity_test.go
go test ./internal/interpreter -run 'TestAutomationEventWriteBack(RollsBackFailedAndPriorWritesInReverseOrder|ReportsRollbackFailure)$' -count=1
go test -race ./internal/interpreter
go test ./...
go test -race ./...
go vet ./...
```
