# WithEvents host callback panic containment

Date: 2026-12-07

## Change

Added `invokeWithEventsCallback` to contain panics raised while a host event
source invokes a VBA `WithEvents` handler. Both metadata-aware Automation event
callbacks and legacy value-only event callbacks now execute behind this
boundary.

This closes a gap beside the existing `RaiseEvent` protection: `RaiseEvent`
already converted subscriber panics to errors, but external sources enter
through the callback closures installed by `bindWithEvents`. A panic during
VBA handler execution, Automation ByRef write-back, or host-provided reference
access must not unwind through a COM/host callback boundary.

Error-valued panics are wrapped with `%w`, preserving `errors.Is` and
`errors.As` inspection. The callback lease is still released by its defer
when a panic occurs.

## Regression coverage

Added
`TestWithEventsAutomationCallbackConvertsHostReferencePanicToError`.
It drives a metadata-aware Automation event through a ByRef handler, injects
a panic from the host's writable reference, and verifies that the callback
returns a contextual error while preserving the original panic cause.

## Commits

- `90d5470c6a3a85ed5b27a19185472b5095384a36` — contain panics at both WithEvents callback entry points.
- `d6809dfef5da7785537405a8fef7adad72287b25` — add Automation ByRef write-back panic regression test.
- `069787bdf4140db46a7a82834de285004decaf8d` — assert callback lease cleanup after panic.

## Verification

Source and test are committed. No successful GitHub Actions run or local Go
test execution has been confirmed in this session. The latest observed Actions
jobs were marked failed before returning job steps or downloadable diagnostic
artifacts. Run on a Go 1.23 environment:

```sh
gofmt -w internal/interpreter/events.go internal/interpreter/automation_events_test.go
go test ./internal/interpreter -run '^TestWithEventsAutomationCallbackConvertsHostReferencePanicToError$' -count=1
go test -race ./internal/interpreter -run '^TestWithEventsAutomationCallbackConvertsHostReferencePanicToError$' -count=1
go test ./...
go test -race ./...
go vet ./...
```
