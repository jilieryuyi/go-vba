# WithEvents Automation writable-parameter signature validation

Date: 2026-12-07

## Change

`classInstance.validateExternalWithEventsHandler` now validates the VBA
parameter passing mode against the Automation source-interface metadata.

A source parameter requires a VBA `ByRef` declaration when either:

- the Type Library marks `ByReference`; or
- its COM direction is `out` or `inout`.

An `in` parameter without the ByReference flag remains compatible with a VBA
`ByRef` handler. The interpreter can pass such an argument through a
temporary cell, and must not write it back to host storage. This preserves the
existing input-only behavior.

The passing-mode validation is independent of the handler's declared VBA
type. In particular, declaring the handler parameter as `Variant` does not
bypass a writable-storage requirement.

Validation occurs before event subscription is installed, so an incompatible
sink signature cannot leave a partially active connection-point callback.

## Regression coverage

Added `TestWithEventsRejectsByValHandlerForWritableAutomationParameter`.
It covers:

- explicit `ByReference` plus `inout`;
- `out` direction even when the redundant ByReference flag is absent;
- a `Variant` handler parameter, proving type flexibility does not bypass
  ByRef requirements.

Each case verifies that binding fails and no event callback is installed.
The existing `TestWithEventsAutomationEventWritesBackByRefArgument` continues
to cover successful ByRef write-back and input-only non-write-back behavior.

## Commits

- `064630c3d032765608da55a4456488a4ac8b84ad` — validate writable event parameter passing.
- `d06a6df0d7714203585464bd26915a87d44cd5ec` — add incompatible signature regression tests.
- `c356eb930962f84f8699c916483b9349945fa266` — ensure Variant declarations do not bypass ByRef validation.
- `bce3e92ae191f22ab7190c17b09ebea843334e70` — cover Variant handler signatures.
- `3bd13d965132b24fb919edec45df23c7aa06fe4e` — keep the test fixture minimal.

## Verification

The source and tests are committed. No successful CI or local Go test run is
confirmed in this session. Run:

```sh
gofmt -w internal/interpreter/events.go internal/interpreter/automation_events_test.go
go test ./internal/interpreter -run 'TestWithEvents(RejectsByValHandlerForWritableAutomationParameter|AutomationEventWritesBackByRefArgument)$' -count=1
go test -race ./internal/interpreter
go test ./...
go test -race ./...
go vet ./...
```

The existing GitHub Actions runs on the preceding host-event callback work
were marked failed without usable step logs. That does not establish whether
the failure is source-related; the new validation change still requires a
clean CI run.
