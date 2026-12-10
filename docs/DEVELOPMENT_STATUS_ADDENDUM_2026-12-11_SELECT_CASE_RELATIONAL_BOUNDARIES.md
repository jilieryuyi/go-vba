# Development status addendum — Select Case relational boundaries

Date: 2026-12-11

## Change

Added `internal/interpreter/select_case_relational_boundaries_test.go` with integration coverage for the remaining relational `Case Is` operators and their boundary behavior:

- `>`: true above the threshold and false exactly at the threshold;
- `<=`: true exactly at the threshold;
- `<>`: true for a different value and false for an equal value.

The tests execute parsed VBA procedures through the interpreter rather than testing an isolated comparison helper. This complements the existing `>=` and `<` coverage in `select_case_test.go`.

No production implementation was changed in this increment.

## Commit

- `d74758cda74c4f636384d01096177365e5f8e39f` — relational Select Case boundary tests.

## Validation

The test file is committed but has not been executed locally. The latest Actions run observed before this change failed both Go 1.23 jobs before job steps were initialized (`runner_id=0`, `steps=null`, `logs_url=null`). That is an infrastructure failure signature, not a source-level test result. No passing test claim is made.

## Next

1. Restore a functioning CI runner and execute the focused interpreter tests.
2. Add the remaining Select Case evaluation-order regression: verify the selector expression is evaluated exactly once, even when several Case clauses are examined.
3. Continue with mixed-type Variant comparison and module-scoped Option Compare integration cases, preserving the caller/callee comparison-mode isolation already covered by the project-reference tests.
