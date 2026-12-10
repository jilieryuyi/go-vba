# Nested typed-object array ReDim/Erase ownership — 2026-12-10

## Regression added

Added `internal/interpreter/udt_nested_typed_object_array_redim_erase_ownership_test.go`.

The test creates a UDT field declared as a dynamic array of a concrete Class type and stores two independently constructed class instances in it.

It then exercises the actual VBA statements against the nested field:
- `ReDim Preserve source.Items(0 To 0)`: the retained element must remain live and the truncated element must be disposed;
- `Erase source.Items`: the remaining element must be disposed and the dynamic array must become unallocated.

The test also releases inspection snapshots explicitly and checks that context teardown leaves no registered class instances. This complements the nested ByVal isolation and forwarded ByRef writeback regressions.

## Validation

Committed, but no local Go test execution is available in this workflow. CI results must be checked before claiming the regression passes.
