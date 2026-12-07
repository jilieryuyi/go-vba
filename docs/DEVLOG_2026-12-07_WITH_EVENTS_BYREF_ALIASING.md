# Automation event ByRef alias semantics

Date: 2026-12-07

## Problem

The Automation event callback retained source references for final write-back, but previously invoked the VBA handler with value-only arguments. Two handler parameters that represented the same caller storage therefore behaved like independent local values inside the handler. A final ordered write-back could not reproduce VBA ByRef aliasing: for example, incrementing both aliases should increment the shared value twice.

## Implementation

- Build invocation-local staged references for writable ByRef event parameters.
- Group staged references by the event adapter's stable reference identity, or by the comparable reference handle for legacy adapters.
- Give each alias a shared staged value and expose the identity through runtime.ArgumentReferenceIdentity, allowing the existing class procedure binder to preserve aliasing during execution.
- Keep staged writes isolated from the Automation source. The event callback's outer write-back remains the only operation that mutates source storage.
- Deduplicate final write-back by physical reference identity, so each aliased source location is snapshotted and written once.

## Regression coverage

TestAutomationEventByRefAliasesShareOneVBAStorageCell verifies that two ByRef event parameters referencing the same location both observe each increment and produce a final value of 12 from an initial value of 10. It uses two distinct adapter wrapper objects with the same stable identity and checks exactly one host snapshot and one host write.

The rollback regression now injects failure on the single unique aliased write and verifies restoration of the original value.

## Verification

No successful local or CI test run is confirmed in this session. Run:

```sh
gofmt -w internal/interpreter/events.go internal/interpreter/automation_events_test.go
go test ./internal/interpreter -run 'TestAutomationEventByRef(AliasesShareOneVBAStorageCell|AliasedArgumentsRollbackToOriginalValue|AliasedArgumentsUseParameterOrder)$' -count=1
go test -race ./internal/interpreter
go test ./...
go test -race ./...
go vet ./...
```
