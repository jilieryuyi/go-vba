# Indexed Property Set named Resume retry

Date: 2026-12-06

## Scope

Cover bare `Resume` retry semantics for an indexed object-valued `Property Set`, including ByRef index and object-value aliases.

## Scenario

The setter increments a class-local attempt counter, increments its ByRef index, and replaces its ByRef object value with `Nothing`. Its first activation raises error 752. The caller's named handler records `Err.Number` and executes bare `Resume`. The same `Set` statement is retried; the setter executes a second time and completes the assignment.

## Assertions

- The setter is entered exactly twice.
- The index is incremented twice and the ByRef object replacement remains visible after the first failure.
- The caller continues after the retried statement and retains the original Err metadata for inspection.
- Procedure and handler state is restored after completion.

## Regression

`TestIndexedPropertySetNamedResumeRetriesFailedSetterStatement` in `internal/interpreter/indexed_property_set_named_resume_retry_test.go`.

## Verification

The regression was committed but not executed in this workflow. A passing result requires actual Go test execution logs or a successful CI run with test steps.
