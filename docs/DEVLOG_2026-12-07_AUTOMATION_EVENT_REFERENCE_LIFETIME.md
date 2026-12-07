# Automation event reference lifetime guards

Date: 2026-12-07

## Change

Applied the optional `DispatchReferenceLifecycle` contract to the interpreter's Automation `WithEvents` ByRef write-back path:

- Validate before taking the original caller-storage snapshot.
- Validate again immediately before each forward host write.
- Validate before each rollback write.
- If a reference expires before a forward write, compensate only earlier writes; do not attempt to restore a location that was never written.
- If a write reports an error, include that current location in rollback because the adapter may have partially mutated it.

The event callback remains synchronous as required by `AutomationEventSource`. Unlike `AutomationDispatchReferenceSet`, this event helper has no durable retry owner for failed compensation; it reports an explicit `rollback incomplete` error rather than retaining references beyond the callback lifetime.

## Regression coverage

- `TestAutomationEventWriteBackRejectsExpiredReferenceBeforeSnapshot`
- `TestAutomationEventWriteBackRejectsReferenceExpiredAfterSnapshot`

## Verification

No local Go commands were executed. Run:

```sh
gofmt -w internal/interpreter/events.go internal/interpreter/automation_event_identity_test.go
go test ./internal/interpreter -run 'TestAutomationEventWriteBackRejects(ExpiredReferenceBeforeSnapshot|ReferenceExpiredAfterSnapshot)$' -count=1
go test -race ./internal/interpreter
go test ./...
go test -race ./...
go vet ./...
```
