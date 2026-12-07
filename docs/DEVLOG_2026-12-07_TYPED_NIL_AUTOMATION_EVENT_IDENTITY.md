# Typed-nil Automation event reference identities

Date: 2026-12-07

## Problem

An adapter may implement `AutomationEventReferenceIdentity() any` and return an interface containing a typed nil pointer (or another nil-capable typed value). Such an interface is not equal to nil in Go. The previous identity validation accepted it because the dynamic type was comparable.

Every adapter returning the same typed nil identity would then be grouped as one physical Automation storage location. That could merge unrelated ByRef event arguments and cause incorrect aliasing and write-back.

## Change

`automationEventReferenceKeyFor` now checks nil-capable dynamic values before accepting a stable identity. A typed nil identity is treated as unavailable; the reference's own comparable handle is used as the conservative fallback. This avoids merging distinct references when the adapter has not supplied a usable stable identity.

The check covers channels, functions, interfaces, maps, pointers, slices, and unsafe pointers. Non-comparable non-nil identities continue to fall back to the reference handle.

## Regression test

`TestAutomationEventReferenceKeyRejectsTypedNilStableIdentity` verifies that two distinct comparable reference handles returning the same typed-nil identity remain separate and use handle-based keys.

## Verification

No Go test command was executed in this session. Run:

```sh
gofmt -w internal/interpreter/events.go internal/interpreter/automation_event_identity_test.go
go test ./internal/interpreter -run 'TestAutomationEvent(StagedReferenceIdentityDoesNotUseFormattedHostIdentity|ReferenceKeyRejectsTypedNilStableIdentity)$' -count=1
go test -race ./internal/interpreter
go test ./...
go test -race ./...
go vet ./...
```
