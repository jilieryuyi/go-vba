# Indexed Property Get/Set caller named handlers

Date: 2026-12-06

## Scope

Extend caller named-handler coverage across all three indexed property accessor kinds. The existing indexed Property Let regression covers the value setter; this batch adds indexed Property Get and Property Set.

## Property Get scenario

The getter increments a ByRef index and raises error 741. The caller assigns the expression to a preinitialized target under `On Error GoTo Failed`. The handler captures `Err.Number` and executes `Resume Next`.

Expected behavior: the index write remains visible, the failed expression does not overwrite the target, and execution continues after the read statement.

## Property Set scenario

The setter increments a ByRef index, assigns Nothing to a ByRef object argument, and raises error 742. The caller's named handler captures the error and resumes after the failed Set statement.

Expected behavior: both completed ByRef writes remain visible; the caller continues; Err metadata and execution-frame cleanup remain correct.

## Regression tests

- `TestIndexedPropertyGetByRefErrorUsesCallerNamedHandler`
- `TestIndexedPropertySetByRefErrorUsesCallerNamedHandler`

Both are in `internal/interpreter/indexed_property_get_set_named_handler_test.go`.

## Verification

Source and test files were committed, but the tests have not been executed in this workflow. Require actual runner allocation and test-step output before reporting a pass.
