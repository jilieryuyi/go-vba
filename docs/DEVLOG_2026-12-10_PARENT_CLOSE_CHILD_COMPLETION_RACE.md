# Parent Close racing child completion — 2026-12-10

## Regression coverage

Added `TestEnvironmentParentCloseRacingChildCompletion` to `internal/interpreter/environment_parent_lifecycle_regression_test.go`.

Across 100 iterations, a child Environment is held inside a Host Release callback while a parent Close goroutine is prepared. Releasing the callback and starting the parent attempt from a shared barrier exercises the narrow window between child cleanup completion and removal from the parent's children map.

Allowed outcomes are:
- Parent sees the child as still live and returns a retryable lifecycle error; after child Close completes, a parent retry succeeds.
- Parent observes the child's published completion and closes successfully.

The test asserts that the child has completed before the parent is considered complete, the parent never reports completion alongside an error, and the Host Release callback executes exactly once.

The production ordering currently publishes `child.closeComplete` only after all child-owned cleanup succeeds, then removes the child from the parent map. Parent Close checks the atomic completion flag while holding the children-map mutex. The test targets that publication/removal boundary without changing this protocol.

## Verification

Test commit: `50f93ca45f30a69f1841e6f794fd4d0fce765161`.

No local Go test or race test was executed. CI must be checked for actual job steps and logs; an empty job-step list is not evidence of a passing or failing test.
