# Nested Property Get failure and setter dispatch

Date: 2026-12-06

## Scope

Verify evaluation ordering when a failing indexed Property Get supplies the index expression for an outer indexed Property Let or Property Set.

## Scenario

The inner getter mutates its ByRef index and raises error 753. The caller executes both an outer indexed `Property Let` assignment and an outer indexed `Property Set` assignment under `On Error Resume Next`.

## Expected semantics

- Failure evaluating the index expression prevents dispatch of the outer setter.
- The inner getter's completed ByRef write remains visible; it is not rolled back by the later error.
- The caller resumes after each failed assignment.
- Neither outer setter body runs.
- Err metadata and procedure execution state remain coherent.

## Regression

`TestNestedPropertyGetFailurePreventsOuterIndexedSetterDispatch` in `internal/interpreter/nested_property_get_failure_setter_dispatch_test.go`.

## Verification

The regression was committed but not executed in this workflow. No test pass is claimed.
