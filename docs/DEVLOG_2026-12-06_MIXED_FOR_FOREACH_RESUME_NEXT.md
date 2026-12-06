# 2026-12-06 — Mixed For / For Each Resume Next

## Scenario

An inner `For Each` runs inside an outer numeric `For`. A runtime error occurs in a nested `If` on the first enumerated item of the first outer iteration. A procedure-level handler executes `Resume Next`.

## Assertions

- The failing assignment is skipped.
- The remaining statements for the current enumerated item execute once.
- The enumerator continues from its existing position; it is not recreated during recovery.
- The second outer iteration gets its own enumerator.
- The outer loop completes both iterations.

Expected counters are `count=4`, `tailCount=4`, and `outerCount=2`; the enumerable factory is called exactly twice, once for each outer iteration.

## Validation

Committed as a regression test. It remains unverified until GitHub Actions allocates a runner and executes the Go test suite.
