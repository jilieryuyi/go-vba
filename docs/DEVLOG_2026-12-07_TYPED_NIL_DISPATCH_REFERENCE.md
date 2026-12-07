# Typed-nil Automation DispatchReference handling

Date: 2026-12-07

## Problem

A Go interface can be non-nil while holding a typed nil pointer. An Automation event argument could therefore pass a plain `Reference != nil` check even though its DispatchReference receiver is nil. Calling an optional stable-identity method, Read, or Write on such a value could panic inside the host callback.

## Change

- Added `isNilAutomationDispatchReference` to detect nil interfaces and typed-nil values across nil-capable Go kinds.
- `automationEventReferenceKeyFor` now rejects typed-nil references before invoking the adapter's stable-identity capability.
- Event staging ignores a typed-nil reference rather than manufacturing a writable staged alias for a nonexistent host location.
- Event write-back returns a contextual error naming the WithEvents field, event, and ByRef parameter instead of invoking a nil receiver.

The helper is intentionally limited to nil detection; it does not call adapter methods or inspect adapter-owned identity values.

## Regression coverage

- `TestAutomationEventReferenceKeyRejectsTypedNilDispatchReference`
- `TestAutomationEventWriteBackReportsTypedNilDispatchReference`

These tests verify both the identity helper and the actual write-back boundary.

## Verification

No Go command was executed in this session. Run:

```sh
gofmt -w internal/interpreter/events.go internal/interpreter/automation_event_identity_test.go
go test ./internal/interpreter -run 'TestAutomationEvent(ReferenceKeyRejectsTypedNilDispatchReference|WriteBackReportsTypedNilDispatchReference|StagedReferenceIdentityDoesNotUseFormattedHostIdentity|ReferenceKeyRejectsTypedNilStableIdentity)$' -count=1
go test -race ./internal/interpreter
go test ./...
go test -race ./...
go vet ./...
```
