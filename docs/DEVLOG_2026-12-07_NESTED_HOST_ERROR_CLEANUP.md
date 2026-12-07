# Nested Host invocation error cleanup

Date: 2026-12-07

## Change

Added `TestNestedHostMemberErrorCleansInnerResultAndBothArgumentScopes` to `internal/interpreter/host_member_ownership_test.go` (commit `8261abb7`).

The same EvaluationContext enters an outer Host member call and re-enters an inner call. The inner adapter returns an owned object result together with an error. The test verifies that:
- the original inner error remains discoverable through the outer boundary;
- the inner raw result is released even though the adapter also returned an error;
- inner and outer argument snapshots are both released;
- no failed cleanup obligation is left queued when all Releases succeed;
- a later context Close does not release any of those values again.

Each of the outer argument, inner argument, and inner error-path result must be released exactly once.

## Verification

No local Go test or gofmt result is claimed. CI runner-backed execution is still required.
