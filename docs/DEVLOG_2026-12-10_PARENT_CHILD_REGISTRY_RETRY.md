# Parent child-registry retry invariants — 2026-12-10

## Regression coverage

Added `TestEnvironmentParentChildRegistryTracksRetryCompletion` to `internal/interpreter/environment_parent_lifecycle_regression_test.go`.

The test creates two children under one parent:
- One child owns an indexed l-value cleanup that fails once and must remain registered until its retry succeeds.
- The other child closes successfully and must be removed from the parent's registry immediately after successful completion.

It checks registry membership under `childrenMu`, verifies that the parent refuses to complete while the failed child's cleanup obligation remains, and confirms that successful retry removes the final child entry so the parent can close.

This complements the existing nested hierarchy and child-completion race tests by asserting the concrete ownership registry contents, not only the public Close results.

## Implementation review

Reviewed the full `Environment.Close` completion path. The implementation publishes `closeComplete` only when the accumulated cleanup result is nil, then removes the child from its parent's map while holding the parent's `childrenMu`. Parent Close reads each child's atomic completion flag while holding that same map mutex. No production change was justified by this review.

## Verification

Regression test commit: `302b0067a950401b6c897b7e73f95d44178e30e8`.

No local Go test or race test was executed in this environment. CI results should be interpreted from available job logs; empty step lists do not establish test outcomes.
