# Nested Property accessor error-handler isolation

Date: 2026-12-06

## Scope

Verify independent `On Error GoTo` handlers across a nested Property Get, an outer Property Let, and the caller procedure.

## Scenario

1. The inner Property Get raises error 754, captures it in its own handler, executes `Resume Next`, and returns a value.
2. The outer Property Let consumes that value, raises error 755, captures it in its own handler, and executes `Resume Next`.
3. After its own recovery, the outer setter raises error 756. The caller's handler must still be active and capture this third error.

## Assertions

- The getter, setter, and caller capture 754, 755, and 756 respectively.
- The getter returns its post-recovery value and the outer setter continues after the nested getter returns.
- The outer setter continues after its own handler and the caller continues after its handler.
- Final Err metadata corresponds to error 756.
- Procedure frames and handler state are restored.

## Regression

`TestNestedPropertyAccessorHandlersRemainIsolatedAcrossThreeFrames` in `internal/interpreter/nested_property_accessor_handler_isolation_test.go`.

## Verification

The regression is committed but has not been executed in this workflow. No passing result is claimed.
