# Nested Host result-retain rollback

Date: 2026-12-07

## Change

Added `TestNestedHostMemberOuterResultRetainFailureRollsBackInnerResult` to `internal/interpreter/host_member_ownership_test.go` (commit `6f0bc258`).

The inner Host invocation succeeds and returns an independently retained object. The outer Host invocation then attempts to retain that result, but its AddRef fails on the second clone attempt. The regression checks that:
- the inner result's original temporary is released after the inner snapshot is made;
- the inner retained result is released when the outer snapshot cannot be made;
- the outer argument is still released;
- no Variant or partial-clone cleanup obligation is lost or spuriously retained;
- a subsequent context Close does not double-release any object.

The expected result-object Release count is exactly two: the inner raw temporary and the inner retained result rolled back by the outer boundary.

## Verification

No local Go test or gofmt result is claimed. CI runner-backed execution is required.
