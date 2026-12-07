# Reentrant nested Host member ownership

Date: 2026-12-07

## Change

Added `TestHostMemberCallSupportsNestedReentryWithIndependentResultOwnership` to `internal/interpreter/host_member_ownership_test.go` (commit `6bbc2038`).

The regression invokes `EvaluationContext.invokeHostMemberCall` recursively from an outer Host callback using the same context. The inner call returns an alias of its input object; the outer call then returns the inner retained result.

It verifies that:
- nested Host invocation is safe on the same EvaluationContext;
- each invocation establishes an independent retained result reference;
- inner argument cleanup and outer argument cleanup do not invalidate the result;
- the final result is released exactly once by its consumer;
- a subsequent context Close does not double-release already-transferred or closed references.

The inner object's expected lifecycle is three AddRefs and three Releases: initial call argument, inner retained result, outer retained result; the two intermediate snapshots are released at their respective invocation boundaries, and the final result is released by the caller.

## Verification

No local Go test or gofmt result is claimed. GitHub Actions has repeatedly failed before runner allocation; a runner-backed CI result is still required.
