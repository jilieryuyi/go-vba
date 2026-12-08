# Development log — Host array alias transactions

Date: 2026-12-08

## Scope

Moved Host storage identity coverage from helper-level tests into actual VBA statement execution.

## Ordinary Host member targets

Added duplicate-target tests for:
- `ReDim obj.Values(0 To 2), obj.Values(0 To 3)`
- `Erase obj.Values, obj.Values`

The fixture tracks writes. The tests require rejection before any Host write and verify that array bounds and a sentinel element remain unchanged.

## Indexed Host property targets

Added equivalent tests for repeated indexed Property Get/Let storage:
- `ReDim obj.Item(0)(0 To 2), obj.Item(0)(0 To 3)`
- `Erase obj.Item(0), obj.Item(0)`

The tests verify no indexed-property write occurs and that the original array remains intact.

## Commits

- Ordinary member transaction tests: `1b9512374f372badc1d9d5691af8b3e2694fff6b`
- Indexed member transaction tests: `0ee15012eb0fced8c4035d5cd073dc4a61dde8d9`

## Validation

No Go test execution output is available. Tests are not claimed as passing. Confirm parser acceptance and execution on an available Go runner before treating this coverage as validated.
