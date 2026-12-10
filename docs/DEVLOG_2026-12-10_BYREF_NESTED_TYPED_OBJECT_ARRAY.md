# ByRef nested typed-object array writeback — 2026-12-10

## Regression added

Added `internal/interpreter/udt_nested_typed_object_array_byref_writeback_test.go`.

The test creates a UDT with a dynamically allocated array of a concrete Class type. A VBA-created object is stored in the nested array. A ByRef procedure replaces that slot with Nothing, and a second procedure forwards the UDT ByRef through another frame.

Assertions cover both sides of the ownership contract:
- the caller's nested array slot becomes Nothing (write-through);
- after the test releases its independent inspection snapshot, the old class instance is disposed when the array slot loses its final owned reference;
- context teardown leaves no registered class instances.

This complements the ByVal nested typed-object-array test, where replacing the callee's slot must not alter the caller's slot.

## Validation

Committed but not executed locally. CI must be inspected; no pass is claimed until a successful test run is available.
