# 2026-12-06 — ByVal snapshot of a complete UDT array element

## Change

Added `TestByValUDTArrayElementNestedMutationDoesNotWriteBack` in `internal/interpreter/udt_array_element_byval_snapshot_test.go`.

The test passes the complete `records(0)` UDT value to a ByVal Variant parameter, mutates its nested `Payload.Value` field, and observes the local result.

Expected behavior:

- Caller `records(0).Payload.Value` remains 11.
- The callee observes 111 after adding 100 to its local snapshot.

This complements the existing scalar-field ByVal test: the argument itself is now the complete array element, rather than an individual nested scalar field.

## Verification boundary

The test was committed, but no local Go test execution was performed. CI was queued when inspected; this document does not claim a passing result. No production runtime change was made without an actionable failing reproduction.

## Next

- Inspect the queued CI run and its job logs.
- Add an object-valued UDT field case to distinguish value-field isolation from referenced object identity.
- If the test exposes a failure, trace argument materialization and array-element l-value handling before changing runtime code.
