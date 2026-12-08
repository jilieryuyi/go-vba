# Development Log — Shared Object Lifetime Under Set Nothing

Date: 2026-12-08

## Change

Added `TestSetNothingTerminatesSharedObjectOnlyAfterLastReference` to `internal/interpreter/class_lifecycle_test.go`.

The integration scenario creates one class instance and stores it in two typed VBA object variables. It then verifies:

- Both variables initially refer to a non-Nothing object.
- `Set first = Nothing` clears only the first variable.
- The second alias remains usable and can invoke an instance function.
- `Class_Terminate` has not run while the second alias remains.
- `Set second = Nothing` releases the final reference and runs `Class_Terminate` exactly once.
- Repeated `Set ... = Nothing` and EvaluationContext.Close do not run termination again.

This test exercises language-level Set assignment, alias ownership, object identity checks, member invocation after one alias is cleared, and final class teardown in one flow.

## Validation

The test was committed but not executed locally. GitHub Actions workflow `47960969548` completed with both Go 1.23 and Windows native Automation jobs failed; both job records had no step summaries or downloadable logs. No test pass is claimed.
