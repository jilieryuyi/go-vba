# Development status addendum — Select Case evaluation error propagation

Date: 2026-12-11

## Change

Added `internal/interpreter/select_case_error_propagation_test.go`.

The integration test exercises three independent failure points:

- Selector expression evaluation fails.
- A Case test expression fails.
- The upper-bound expression of a Case range fails.

Each procedure has observable side effects in its Case body and Case Else body. Assertions verify the evaluation error is returned and neither body runs after the failure.

No production code change was necessary: `executeSelect` and `matchCaseTest` already return selector, Case-test, and range-bound evaluation errors before executing a body.

## Commit

- `0a31aff550f027ffa22a43501def3c1827470322` — Select Case evaluation error propagation tests.

## Validation

The test is committed but has not been executed locally. Recent Actions jobs continue to fail before runner initialization (`runner_id=0`, `steps=null`, `logs_url=null`). No passing test claim is made.

## Next

- Validate all Select Case integration tests on an initialized runner.
- Review VBA Null comparison behavior specifically; do not infer it from ordinary Boolean conversion.
- Move to broader control-flow conformance after the Select Case test batch is executable.
