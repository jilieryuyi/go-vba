# Optional ByRef forwarding across nested error unwinding

Date: 2026-12-08

## Change

Added `internal/interpreter/procedure_optional_byref_nested_error_test.go`.

The test passes an Optional Variant ByRef parameter through an intermediate procedure. The leaf procedure increments the parameter and then raises an error. It exercises both storage cases:

- Omitted parameter with default 10: the nested increment is visible within the callee-owned storage but does not mutate the caller's unrelated variable.
- Explicitly supplied caller variable: the nested increment is written through to caller storage (30 becomes 31).

The caller handles both failures with `On Error Resume Next`. The final assertion checks Err metadata and that procedure/execution frames are restored.

Commit: `82817b3a7bc2c7258b3e83276e40d1b4527b6dfb`.

## Validation

Not compiled or executed. GitHub Actions jobs did not expose runner steps or logs.

## Next

Extend the same boundary check to Property Get/Let/Set accessors and verify behavior when an intermediate procedure has its own active error handler.
