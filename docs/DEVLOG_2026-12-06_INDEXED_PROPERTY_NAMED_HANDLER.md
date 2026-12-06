# Indexed Property Let caller named handler

Date: 2026-12-06

## Scope

This regression extends indexed setter error-handler coverage from caller `On Error Resume Next` to a caller-installed named handler (`On Error GoTo label`). It focuses on the boundary between an indexed Property Let accessor and the statement stream that invoked it.

## Scenario

The Property Let accessor receives its index and assigned value as true ByRef parameters. It increments both values and then raises a VBA runtime error. The caller's named handler captures `Err.Number`, executes `Resume Next`, and returns to the statement immediately following the failed indexed assignment.

## Required behavior

- The accessor error transfers to the caller's enabled, inactive handler.
- Completed ByRef writes are not rolled back during error propagation.
- `Resume Next` resumes after the failed setter statement rather than retrying it.
- Err number, source, and description remain observable to the caller.
- Procedure and execution frames are restored after the caller completes.

## Regression

`TestIndexedPropertyLetByRefErrorUsesCallerNamedHandler` in `internal/interpreter/indexed_property_setter_named_handler_test.go` covers the scenario and asserts the resulting values and runtime state.

## Verification

The test was added, but it has not been executed in this workflow. A successful CI result requires visible runner allocation and test steps; queued or failed jobs without logs are not evidence of a passing test.
