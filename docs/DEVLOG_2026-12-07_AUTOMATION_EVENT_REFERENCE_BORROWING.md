# Automation event reference borrowing and callback completion

Date: 2026-12-07

## Ownership boundary

Automation event argument references are borrowed from the event source for one synchronous callback. The source owns the native reference and its COM apartment/thread affinity. It must keep the reference valid and accessible until the handler returns. The interpreter must not retain that borrowed reference for asynchronous work or a retry after callback completion.

The interpreter performs snapshot, handler execution, write-back, and best-effort rollback inside the callback. If rollback fails, the callback returns an explicit error. Any recovery that must continue after callback return belongs to the adapter/source, because only that owner can safely marshal work to the correct apartment and retain the native reference.

This deliberately avoids a process-wide retry registry and avoids extending COM object lifetimes beyond the source's defined callback scope.

## Contract and regression test

- Documented callback-scoped borrowing, apartment accessibility, and source-owned post-callback recovery in `internal/runtime/events.go`.
- Extended `TestWithEventsAutomationEventWritesBackByRefArgument` so the source inspects caller storage immediately after the handler returns but before its own event-dispatch method returns. It asserts that the ByRef update is already visible.

## Verification

No local Go commands were executed. Run:

```sh
gofmt -w internal/runtime/events.go internal/interpreter/automation_events_test.go
go test ./internal/interpreter -run '^TestWithEventsAutomationEventWritesBackByRefArgument$' -count=1
go test -race ./internal/interpreter
go test ./...
go test -race ./...
go vet ./...
```
