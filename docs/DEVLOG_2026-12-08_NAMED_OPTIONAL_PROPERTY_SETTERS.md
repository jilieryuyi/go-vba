# 2026-12-08 — Named Optional Property setter indices

## Change

Expanded indexed Property Let/Set regression coverage for named omitted Optional index arguments. The assignment RHS remains the setter's implicit final value argument; it is not part of the caller-visible named index namespace.

## Coverage

- Property Let: `item.Item(row:=2, column:=) = 5` applies the declared default for column and binds 5 to the implicit final value slot.
- Property Set: `Set item.Child(row:=3, column:=) = sourceObject` applies the index default while preserving object identity in the implicit value slot.
- A named argument matching the setter's final value parameter name is rejected as an unknown index name before evaluating either index or RHS expressions.

## Verification

Tests are committed but have not been executed in a Go runner in this session. CI status must be checked independently; queued jobs or runner-allocation failures are not passing test evidence.
