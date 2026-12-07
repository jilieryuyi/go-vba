# Runtime validation of trailing Optional Automation event arguments

Date: 2026-12-07

## Change

The metadata-aware `WithEvents` callback may omit extra trailing host
arguments only when each omitted `AutomationEventArgument` is itself marked
`Optional`.

The Type Library remains the source for binding-time signature validation.
The callback-time check is a second defensive boundary: if an adapter's
runtime argument metadata disagrees with the registered Type Library and
marks an extra argument as required, the event now fails with a contextual
error instead of silently dropping a required value.

This prevents an adapter metadata inconsistency from turning into a
successfully dispatched but semantically incomplete VBA event call.

## Regression coverage

Extended `TestWithEventsHandlerMayOmitTrailingOptionalAutomationArguments`:

- A trailing Optional argument is supplied by the host and safely omitted by
  the shorter VBA handler.
- The same extra position marked non-Optional at callback time is rejected.
- The handler's observable state is checked to ensure it was not invoked for
  the rejected event.

## Verification

The implementation and regression test are committed. No successful CI or
local Go test run is confirmed in this session. Run:

```sh
gofmt -w internal/interpreter/events.go internal/interpreter/automation_events_test.go
go test ./internal/interpreter -run 'TestWithEventsHandlerMayOmitTrailingOptionalAutomationArguments$' -count=1
go test -race ./internal/interpreter
go test ./...
go test -race ./...
go vet ./...
```
