# WithEvents host callback panic containment

Date: 2026-12-07

## Change

Added `invokeHostEventCallback` to contain panics raised while a host event
source invokes a VBA `WithEvents` handler or a callback registered through the
public `EvaluationContext.SubscribeEvent` API. Metadata-aware Automation event
callbacks, legacy value-only `WithEvents` callbacks, and public subscriptions
now execute behind this boundary. For public subscriptions, argument cloning is also
inside the recovery boundary, so a malformed host-provided Variant cannot panic
before the handler guard is entered.

This closes a gap beside the existing `RaiseEvent` protection: `RaiseEvent`
already converted subscriber panics to errors, but external sources enter
through the callback closures installed by `bindWithEvents`. A panic during
VBA handler execution, Automation ByRef write-back, or host-provided reference
access must not unwind through a COM/host callback boundary.

Error-valued panics are wrapped with `%w`, preserving `errors.Is` and
`errors.As` inspection. The callback lease is still released by its defer
when a panic occurs.

## Regression coverage

Added `TestWithEventsAutomationCallbackConvertsHostReferencePanicToError` and
`TestPublicSubscribeEventConvertsHostCallbackPanicToError`.
It drives a metadata-aware Automation event through a ByRef handler, injects
a panic from the host's writable reference, and verifies that the callback
returns a contextual error while preserving the original panic cause.

## Commits

- `90d5470c6a3a85ed5b27a19185472b5095384a36` — contain panics at both WithEvents callback entry points.
- `f82721bee36a63fa1d596e95311ffd1720ab277f` — extend containment to public `SubscribeEvent` callbacks.
- `40346fb345bb4ba84a2281a5e528bc3effa3e1da` — add direct host-source panic regression coverage.
- `80f75eddf4baadb51fbd2d06830443771564d8da` — generalize the helper and error context.
- `b5d878bcba5ece99e8a2fabe2ccffb53af337a28` — include host argument cloning inside the panic boundary.
- `8c43cf3add12e5500dca85fc5959daf3c5f3d71e` / `acfb52cde6d2151ae2d8766d4fa507fcda21aa5f` — align panic-context assertions.
- `d6809dfef5da7785537405a8fef7adad72287b25` — add Automation ByRef write-back panic regression test.
- `069787bdf4140db46a7a82834de285004decaf8d` — assert callback lease cleanup after panic.

## Verification

Source and tests are committed. No successful GitHub Actions run or local Go
test execution has been confirmed in this session. The latest observed Actions
run `47791057266` ended with both Go 1.23 jobs marked failed, but GitHub returned
no job steps and the log download returned `BlobNotFound`; this is insufficient
to attribute the failure to source code or to confirm compilation. Run on a Go 1.23 environment:

```sh
gofmt -w internal/interpreter/events.go internal/interpreter/automation_events_test.go
go test ./internal/interpreter -run '^TestWithEventsAutomationCallbackConvertsHostReferencePanicToError$' -count=1
go test -race ./internal/interpreter -run '^TestWithEventsAutomationCallbackConvertsHostReferencePanicToError$' -count=1
go test ./...
go test -race ./...
go vet ./...
```
