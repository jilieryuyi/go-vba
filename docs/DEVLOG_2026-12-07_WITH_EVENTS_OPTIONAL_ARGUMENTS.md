# Optional Automation event arguments and shorter VBA sinks

Date: 2026-12-07

## Change

The metadata-aware `WithEvents` callback now forwards only the prefix of
Automation arguments declared by the VBA event handler.

A source interface may expose trailing optional parameters while a VBA sink
procedure declares only the required prefix. Signature validation already
accepted this shape, but dispatch previously forwarded every host argument to
the shorter procedure. The normal procedure binder then rejected the callback
for excess positional arguments.

The callback now caps the supplied argument list at the handler's declared
parameter count. Optional parameters that the handler does declare retain
their existing Missing/default binding behavior. ByRef write-back is still
limited to the handler parameters actually invoked.

## Regression coverage

Added `TestWithEventsHandlerMayOmitTrailingOptionalAutomationArguments`.
The source interface declares a required Long and an optional BSTR. The VBA
handler declares only the Long. The host fires the event with both arguments;
the test verifies dispatch succeeds and the required value reaches the sink.

## Verification

Source and regression test are committed. No passing local test or CI result
is confirmed in this session. Run:

```sh
gofmt -w internal/interpreter/events.go internal/interpreter/automation_events_test.go
go test ./internal/interpreter -run 'TestWithEvents(HandlerMayOmitTrailingOptionalAutomationArguments|RejectsByValHandlerForWritableAutomationParameter|AutomationEventWritesBackByRefArgument)$' -count=1
go test -race ./internal/interpreter
go test ./...
go test -race ./...
go vet ./...
```
