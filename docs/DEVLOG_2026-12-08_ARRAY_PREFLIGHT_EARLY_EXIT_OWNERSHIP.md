# Array preflight early-exit ownership regressions

Date: 2026-12-08

## Scope

Extend the array transaction snapshot-ownership fix beyond invalid target kinds. The transaction must release every owned snapshot when preflight rejects a later target or detects a duplicate target, before any bound evaluation or replacement staging begins.

## Regression coverage

Added `internal/interpreter/array_transaction_preflight_early_exit_test.go`:

- `ReDim first(...), objectValue(...)`: the first array snapshot is acquired, then the later scalar/object target is rejected.
- `Erase first, objectValue`: the first array snapshot is acquired, then the later non-array target is rejected.
- Duplicate `ReDim` and `Erase` targets: the first snapshot is acquired, the duplicate is rejected, and the first snapshot is released.
- Each case verifies the original array bounds remain unchanged where applicable and that object AddRef/Release counts balance both immediately after the rejected operation and after context teardown.

## Validation

The regression source was committed through the GitHub repository API. No Go toolchain ran in this session; gofmt, compilation, focused tests, the full suite, race, vet, and Windows Automation remain unverified. Do not treat the new tests as passing until a functioning CI runner executes them with readable logs.

## Next

Continue the ownership audit across all multi-target array operations, including failures during target resolution, bound conversion, replacement cloning, publication, rollback, and cleanup. Prefer a single failure matrix that asserts both storage atomicity and object-reference balance.
