# Err.Clear across nested Property accessor handlers

Date: 2026-12-06

## Scope

Extend the nested Property Get → Property Let → caller handler regression to exercise `Err.Clear` at multiple call depths.

## Scenario

- The inner Property Get raises 754, captures it in its own handler, calls `Err.Clear`, and resumes to return its value.
- The outer Property Let verifies that the public `Err.Number` is now zero, then raises 755 and handles it with its own still-enabled handler.
- The outer handler calls `Err.Clear` and resumes. A later error 756 must still be handled by the caller's independently configured handler.

## Assertions

- Handler captures remain 754, 755, and 756 at the corresponding levels.
- The outer accessor observes `Err.Number = 0` after the inner handler's `Err.Clear`.
- Both nested accessor continuations and caller continuation execute.
- Final Err metadata corresponds to error 756 and all procedure/handler state is restored.

## Regression

Extended `TestNestedPropertyAccessorHandlersRemainIsolatedAcrossThreeFrames` in `internal/interpreter/nested_property_accessor_handler_isolation_test.go`.

## Verification

The regression is committed but has not been executed in this workflow. No passing result is claimed.
