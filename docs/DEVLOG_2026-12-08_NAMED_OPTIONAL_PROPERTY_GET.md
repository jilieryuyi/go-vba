# 2026-12-08 — Named Optional Property Get arguments

## Change

Added indexed Property Get regression tests for named omitted Optional arguments and reordered named arguments.

## Coverage

- `item.Value(row:=, column:=NextGetColumn())` uses the declaration default for row, evaluates the remaining named expression once, and binds it to column.
- `item.Value(second:=NextGetValue(), first:=NextGetValue())` binds by parameter name while evaluating expressions in source order.

## Verification

The tests are committed. This session has no confirmed Go runner execution; CI runner allocation and actual test results remain pending.
