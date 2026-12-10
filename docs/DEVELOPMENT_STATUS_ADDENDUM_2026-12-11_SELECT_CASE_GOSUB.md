# Development status addendum — Select Case and GoSub continuation

Date: 2026-12-11

## Change

Added `internal/interpreter/select_case_gosub_test.go`.

The test invokes GoSub from a selected Case body, runs a labeled subroutine, and executes Return. It verifies that control resumes at the statement immediately following GoSub inside the selected Case body, then leaves Select Case normally. The Case Else body must remain skipped and the procedure continues after End Select.

This covers an important interaction between structured block execution and the interpreter's legacy GoSub/Return continuation stack.

## Commit

- `0c8dfd94ea7ee4666fc97d073496caeef51053aa` — GoSub/Return inside Select Case regression.

## Validation

Committed but not locally executed. Recent Go and Windows Actions runs still fail during runner initialization with no step or log details. No test pass is claimed.

## Next

- Exercise nested GoSub from a Case body and verify return-stack ordering.
- Exercise error propagation from a GoSub target called inside a Case body.
- Once CI runners initialize, run focused Select Case tests, the full interpreter package, and race tests.
