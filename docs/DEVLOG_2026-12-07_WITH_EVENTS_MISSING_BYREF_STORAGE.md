# Missing Optional Automation event arguments do not access caller storage

Date: 2026-12-07

## Change

A metadata-aware Automation event argument can be both Missing and carry a
ByRef reference descriptor. Missing means the caller omitted the optional
argument; the reference descriptor must not turn that omitted slot into an
observable storage access.

`writeBackAutomationEventArguments` now excludes Missing source arguments
before taking rollback snapshots or staging writes. This prevents an omitted
Optional ByRef argument from being read or overwritten during callback
write-back, even if an adapter supplies a reference alongside the Missing
marker.

## Regression coverage

`TestAutomationEventMissingByRefArgumentDoesNotReadOrWriteReference`
provides a counting reference, marks the event slot Missing, Optional, ByRef,
and [in,out], and verifies that neither Read nor Write is called and the
underlying value remains unchanged.

## Verification

No successful local or CI test run is confirmed in this session. Run:

```sh
gofmt -w internal/interpreter/events.go internal/interpreter/automation_events_test.go
go test ./internal/interpreter -run 'TestAutomationEventMissingByRefArgumentDoesNotReadOrWriteReference$' -count=1
go test -race ./internal/interpreter
go test ./...
go test -race ./...
go vet ./...
```
