# Property setter required-index preflight — 2026-12-06

## Change

Added `TestPropertyLetMissingRequiredIndexDoesNotEvaluateSuppliedIndices` to `internal/interpreter/property_setter_binding_atomicity_test.go`.

The test registers a Property Let accessor with two required index parameters and supplies only the first index as a side-effecting function call. The setter invocation must fail with `runtime.ErrArgumentNotOptional` before evaluating that index expression; the side-effect counter must remain zero.

This covers the class-instance property assignment path directly, rather than relying only on the shared argument planner unit tests or ordinary procedure-call tests.

## Verification

- Test commit: `83b215f370d61d2e8f39b35e0b93b99a2cf8586c`.
- Workflow `47542037822`: both Go 1.23 test and Windows Automation jobs failed before runner allocation (`runner_id=0`, zero steps). The test did not execute in CI. A failed-job retry (attempt 2 of workflow `47542037822`) also failed before either runner was allocated.
- No local test run is claimed.
