# 2026-12-06 — Mixed argument passing for nested fields in UDT array elements

## Change

Added `TestUDTArrayElementNestedFieldMixedByRefAndByVal` in `internal/interpreter/udt_array_element_nested_field_mixed_passing_test.go`.

The test stores a nested UDT value in a Variant array and passes the same nested field three times to one procedure: twice ByRef and once ByVal. The two ByRef parameters must continue to designate the same field through the array-element and nested-field proxy chain. The ByVal scalar snapshot is mutated independently.

Expected behavior from an initial field value of 3:

- Caller `records(0).Payload.Value` becomes 8 after writes through both aliases.
- The callee observes 103 from its ByVal snapshot after adding 100.
- The ByVal mutation does not affect the caller field.

## Scope and verification

This is a focused regression test addition. No production runtime change is made and no local Go test execution was available in this pass. The initial push did not immediately return a workflow run; inspect the follow-up commit's CI status before treating the test as verified.

## Next

- Run the focused test and full Go suite on supported versions.
- Add a corresponding ByVal UDT array-element whole-value snapshot test.
- Cover object-valued fields separately to ensure ByVal copies UDT value structure without cloning referenced object identity.
