# Development status addendum — Select Case evaluation order

Date: 2026-12-11

## Change

Added interpreter integration regressions in `internal/interpreter/select_case_evaluation_order_test.go`:

- The selector is a VBA function with an observable side effect. The test verifies it is evaluated exactly once for the entire Select Case statement.
- A comma-separated Case test list starts with a matching literal followed by a side-effecting function call. The test verifies evaluation stops at the first match and the later test expression is not evaluated.
- The selected Case body runs once and Case Else is skipped.

These cases lock down the current interpreter's intended evaluation order: evaluate the selector once, evaluate Case tests in source order, and stop at the first matching test/clause.

No production code change was made because `executeSelect` already evaluates the selector before iterating clauses and returns immediately on a match. The tests make that behavior explicit and protect it against future refactors.

## Commit

- `8550fe2fa0c8c58ddea1a8fc2ba91c1b6a5b9496` — Select Case evaluation-order regressions.

## Validation

The test is committed but not locally executed. The immediately preceding Actions run for commit `4af80e8` failed before initializing job steps: both Linux and Windows jobs reported `steps=null` and `logs_url=null`. No compiler or test result was produced. Do not treat this as either a source failure or a passing validation.

## Next

1. Obtain a CI run with initialized runners and execute the focused interpreter package tests.
2. Expand error-path coverage: selector evaluation failure, Case test evaluation failure, and range upper-bound evaluation failure must propagate without executing any Case body or Case Else.
3. Add mixed-type Variant comparison coverage for numeric, string, Null, Empty, and object values, matching the VBA comparison rules implemented by the runtime.
