# Nested UDT array ByVal snapshot regression — 2026-12-10

## Coverage added

Added `internal/interpreter/udt_byval_nested_array_field_isolation_test.go`.

The test declares a UDT containing a dynamic array, nests that UDT inside a second UDT, and passes the outer record ByVal to a VBA procedure. The callee mutates an element through the nested field path:

`record.Payload.Values(0) = record.Payload.Values(0) + 100`

The assertions require the callee to observe 107 while the caller's stored nested array remains 7. This extends prior scalar nested-field ByVal coverage to recursive UDT → UDT → dynamic-array storage, exercising the interpreter's value snapshot path rather than only runtime clone rollback.

## Validation

The test is committed but has not been executed in this environment. No pass is claimed. Required checks: gofmt, focused test, full Go 1.23 test suite, race, and vet.

## Architectural boundary

This remains VBA language-runtime behavior. Office document storage/rendering stays in the user's existing Go Office kernel and will be integrated through an adapter later.
