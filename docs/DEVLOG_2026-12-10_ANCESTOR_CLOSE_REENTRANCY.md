# Ancestor Close reentry from descendant Host Release — 2026-12-10

## Regression coverage

Added `TestEnvironmentHostReleaseCanReenterAncestorClose` to `internal/interpreter/environment_parent_lifecycle_regression_test.go`.

A leaf Environment owns a Host object whose Release callback re-enters both its direct parent's and grandparent's `Close` methods. Both ancestor calls must return `ErrEnvironmentCleanupPending` while the leaf is still in its teardown callback. The callback must return without deadlock; the leaf then publishes completion, and the ancestors can be closed in order.

This specifically exercises callback reentrancy across multiple ownership edges, rather than re-entering Close on the same Environment only.

## Implementation review

The current Close path releases the child dispatch lock and does not hold the parent's `childrenMu` while invoking Host cleanup callbacks. Ancestor Close therefore inspects the registered incomplete child and returns a retryable pending error instead of waiting on the callback. The new regression records this expected non-blocking behavior. No production change was justified.

## Verification

Test commit: `2b2569cb3835c2cb08cff7d171503c84c6ef48a1`.

No local Go test or race test was executed. CI logs must be checked for actual test execution; empty job-step lists are inconclusive.
