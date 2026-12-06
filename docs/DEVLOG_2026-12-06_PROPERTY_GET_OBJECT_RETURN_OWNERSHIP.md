# Development Log: Property Get Object Return Ownership

Date: 2026-12-06

## Scope

Add reference-counting coverage for the object returned by a VBA Property Get, distinct from the existing tests for object identity and Function return ownership.

## Change

Added `internal/interpreter/property_get_object_return_ownership_test.go`.

`TestPropertyGetObjectReturnTransfersOwnedReferenceToCaller` builds a class with a private Object field and matching Property Get/Property Set procedures. It stores a host-owned Automation-like object through Property Set, evaluates the Property Get, and verifies:
- the source variable, class field, and caller result each hold an independent reference;
- the Property Get result is a usable Object value;
- releasing one caller-owned result does not invalidate the source or the class field;
- a subsequent Property Get succeeds and its result can be independently released;
- closing the EvaluationContext balances all object-reference clones and releases.

The test uses the existing host-neutral object reference test double. It does not introduce an Office dependency or move host-specific behavior into the language Runtime.

## Validation

Committed but not executed locally. No workflow run was returned for the commit at the time this log was written.

```sh
gofmt -w internal/interpreter/property_get_object_return_ownership_test.go
go test ./internal/interpreter -run '^TestPropertyGetObjectReturnTransfersOwnedReferenceToCaller$' -count=1
go test ./...
go test -race ./...
go vet ./...
```

## Next work

Extend the same ownership assertions to Property Get returning arrays and UDTs containing nested object references. Also cover getter error unwinding and repeated property-chain access, ensuring temporary values are closed exactly once.
