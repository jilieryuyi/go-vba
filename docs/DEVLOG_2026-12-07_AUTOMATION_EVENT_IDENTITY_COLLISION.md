# Automation event staged-reference identity collision

Date: 2026-12-07

## Problem

Automation event ByRef aliases are represented by invocation-local staged references. The procedure binder uses each staged reference's string identity to recognize shared VBA storage.

The previous implementation derived that string by formatting the adapter-owned stable identity with `fmt.Sprintf("%T:%#v", ...)`. Comparable Go values are valid identity keys, but formatting is not an injective encoding: distinct comparable values may implement `fmt.Formatter` and intentionally produce the same display representation. In that case, two unrelated host locations could be mistaken for one VBA ByRef cell.

## Implementation

- Keep host identity equality exclusively in the comparable `automationEventReferenceKey` map key.
- Assign a synthetic identity from the first argument position when a distinct alias group is created.
- Reuse that synthetic identity for all arguments in the same group.
- Do not invoke formatting methods on adapter-provided identity values.

The synthetic identity is scoped to one event invocation; it is not persisted or exposed as a host identity.

## Regression coverage

`TestAutomationEventStagedReferenceIdentityDoesNotUseFormattedHostIdentity` supplies distinct comparable identities whose Formatter output is identical. It verifies that:
- distinct host locations receive distinct staged identities;
- two wrappers with the same stable identity share one staged identity and value;
- writing one alias is visible through the other alias without affecting the distinct location.

## Verification

The source and regression test have been committed, but no successful Go test or CI runner result is confirmed in this session. Run:

```sh
gofmt -w internal/interpreter/events.go internal/interpreter/automation_event_identity_test.go
go test ./internal/interpreter -run 'TestAutomationEvent(StagedReferenceIdentityDoesNotUseFormattedHostIdentity|ByRefAliasesShareOneVBAStorageCell)$' -count=1
go test -race ./internal/interpreter
go test ./...
go test -race ./...
go vet ./...
```
