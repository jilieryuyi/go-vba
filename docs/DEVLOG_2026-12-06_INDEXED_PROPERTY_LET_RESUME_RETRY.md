# Indexed Property Let named Resume retry

Date: 2026-12-06

## Scope

Exercise bare `Resume` at the caller boundary of an indexed `Property Let`. Unlike `Resume Next`, bare `Resume` must retry the statement that raised the error.

## Scenario

The setter increments its ByRef index and assigned value. On the first activation it raises error 751 after the increments. The caller's `On Error GoTo` handler records `Err.Number` and executes bare `Resume`. The same indexed assignment is retried; the setter sees the already-mutated ByRef arguments, increments them again, and now completes.

## Assertions

- The index is incremented twice, proving the setter statement was retried.
- The assigned value is incremented twice and the stored property value reflects the successful second activation.
- The caller captures error 751 and continues after the retried statement.
- Err metadata is preserved and handler/procedure execution state is restored.

## Regression

`TestIndexedPropertyLetNamedResumeRetriesFailedSetterStatement` in `internal/interpreter/indexed_property_let_named_resume_retry_test.go`.

## Verification

The regression was committed but not executed in this workflow. A test pass must be supported by actual runner allocation and test-step output.
