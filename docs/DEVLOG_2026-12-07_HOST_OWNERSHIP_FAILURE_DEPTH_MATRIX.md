# Nested Host ownership failure-depth matrix

Date: 2026-12-07

## Change

Added `internal/interpreter/host_member_ownership_depth_test.go` in commit `164472dd`.

The regression builds a four-level nested Host member invocation chain and injects an AddRef failure at each possible boundary (inner, second, third, and outermost). Each case verifies that:

- the number of AddRef attempts stops at the injected boundary;
- the raw Host result and every successfully retained intermediate result are released exactly once;
- all four independent argument snapshots are released;
- no Variant or partial-clone cleanup obligation is stranded;
- a subsequent EvaluationContext.Close does not repeat completed rollback.

This complements the existing three-level outermost-failure regression with a failure matrix covering every nesting depth.

## Verification

The test is committed. It is not considered verified until a runner-backed Go test job actually starts and completes; workflow jobs that fail before runner assignment do not constitute a test result.
