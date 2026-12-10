# Nested UDT array ByRef writeback — 2026-12-10

## Coverage added

Added `internal/interpreter/udt_byref_nested_array_field_writeback_test.go`.

The test builds an outer UDT containing an inner UDT whose field is a dynamic Long array. A ByRef procedure mutates the nested array element, and a second procedure forwards the ByRef parameter through another procedure frame. The caller must observe the updated value (7 → 17).

This complements the nested UDT array ByVal snapshot test (caller isolation) with the opposite contract (ByRef write-through). It also differs from the existing UDT-array-element proxy tests: here the array is a field nested inside a UDT field, and the whole nested record is forwarded across frames.

## Validation

Committed, not executed locally. CI status must be checked independently; no pass is claimed until a successful job is visible.

## Architecture

This is VBA runtime parameter-passing semantics. Office document/kernel behavior remains delegated to the user's existing Go Office kernel through a future adapter.
