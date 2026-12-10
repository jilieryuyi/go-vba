# ByVal nested typed-object array isolation — 2026-12-10

## Regression added

Added `internal/interpreter/udt_byval_nested_typed_object_array_isolation_test.go`.

The test declares a UDT containing a dynamically allocated array of a concrete Class type. It initializes the first element with a VBA-created object, passes the enclosing UDT ByVal, and replaces the callee's array element with Nothing.

The caller must still observe an Object of the original Class type after the call. This verifies that the nested array container is isolated while object-reference identity remains valid; it guards against a shallow-copy implementation that would let a local element replacement clear the caller's array slot.

## Scope and validation

This is VBA runtime value/reference semantics, not Office document behavior. The change is committed but has not been executed locally. CI must be inspected before claiming the regression passes.
