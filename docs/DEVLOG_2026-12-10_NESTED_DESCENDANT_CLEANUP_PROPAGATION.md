# Nested descendant cleanup failure propagation — 2026-12-10

## Regression coverage

Added `TestEnvironmentNestedCleanupFailureBlocksEveryAncestor` to `internal/interpreter/environment_parent_lifecycle_regression_test.go`.

The test builds a three-level Environment hierarchy and attaches a retryable indexed l-value cleanup obligation to the leaf. The first leaf Close fails transiently. Both the direct parent and grandparent must continue returning `ErrEnvironmentCleanupPending` and must not publish completion.

It also verifies that the original cleanup dependency token remains pending with the same owner while ancestors are blocked, then is completed by the successful leaf retry. Parent and grandparent close only after the descendant has fully completed.

## Implementation review

The parent-child registry is hierarchical rather than a flattened descendant counter: each ancestor refuses teardown while its direct child remains incomplete, and that child's own Close refuses teardown while its child remains incomplete. The regression exercises propagation across both edges and confirms the leaf's retry dependency remains owned until successful Release. No production-code change was warranted.

## Verification

Test commits:
- `0be8088302a720b3ce21c3d45db3c45a5282e8c0`
- `44810cb56b80ebd3ffa0c682feac90be83d54f47`

No local Go test or race test was executed. CI job logs must be inspected before making any pass/fail claim about the test itself.
