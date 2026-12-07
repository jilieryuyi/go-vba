# Nested Host callback panic cleanup

Date: 2026-12-07

## Change

Added `TestNestedHostMemberPanicPreservesCauseAndRetriesBothArgumentCleanups` to `internal/interpreter/host_member_ownership_test.go` (commit `18b42d73`).

The test re-enters `invokeHostMemberCall` on the same EvaluationContext. The inner Host callback panics, and both the inner and outer argument Release hooks also panic on their first attempt.

It verifies that:
- the original nested Host callback panic remains the recovered panic;
- cleanup panic from the inner boundary does not prevent outer-boundary cleanup;
- both failed owned argument graphs are retained in the context cleanup queue;
- `EvaluationContext.Close` retries both obligations and completes teardown;
- each object reference is successfully released exactly once.

No local Go test or gofmt result is claimed. Runner-backed CI remains necessary.
