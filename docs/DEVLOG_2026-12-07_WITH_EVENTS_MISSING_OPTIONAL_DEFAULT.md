# Missing Automation event arguments and VBA Optional defaults

Date: 2026-12-07

## Behavior

An Automation event adapter can represent an omitted optional argument with
`AutomationEventArgument.Missing`. The `WithEvents` callback converts that
metadata into the runtime Missing sentinel before invoking the VBA sink.

The class procedure binder then applies the sink procedure's own Optional
parameter semantics. When the VBA handler declares an Optional parameter with
a default expression, that default is evaluated and bound in the normal class
procedure scope. The source interface's Automation default metadata does not
replace the VBA handler's declared default.

## Regression coverage

`TestWithEventsAutomationMissingArgumentUsesHandlerOptionalDefault` supplies
an omitted optional BSTR argument whose source metadata carries a different
default from the VBA event handler. The test verifies that the handler sees
its own declared default.

This also exercises the existing rule that a Missing Optional ByRef argument
does not read or stage a host reference attached to that omitted slot.

## Verification

No successful CI or local Go test run is confirmed in this session. Run:

```sh
gofmt -w internal/interpreter/automation_events_test.go
go test ./internal/interpreter -run 'TestWithEventsAutomationMissingArgumentUsesHandlerOptionalDefault$' -count=1
go test -race ./internal/interpreter
go test ./...
go test -race ./...
go vet ./...
```
