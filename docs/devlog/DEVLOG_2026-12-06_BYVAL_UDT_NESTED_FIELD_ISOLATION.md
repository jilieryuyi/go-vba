# 2026-12-06 — ByVal UDT nested-field isolation

## Change

Added `TestByValUDTParameterNestedFieldMutationDoesNotWriteBack` in `internal/interpreter/udt_byval_nested_field_isolation_test.go`.

The test passes a nested UDT value to a ByVal procedure parameter. The callee mutates `record.Payload.Value` and records the resulting value. The caller's original field must remain 7 while the callee observes 107.

This extends scalar ByVal coverage to a composite UDT value and specifically checks that a nested-field write through the parameter does not leak back into caller storage.

## Evidence boundary

This is a regression test addition, not a claim that current behavior passes. No local Go test execution was performed. No production code was changed without a failing reproduction. CI results must be inspected for actionable runner steps and logs.

## Next

- Verify the focused test and full suite on Go 1.23.
- If it fails, trace the ByVal argument materialization and nested UDT field l-value path; fix the underlying copy/storage boundary rather than adding special-case behavior.
- If it passes, extend coverage to UDT arrays and nested UDT fields within array elements.
