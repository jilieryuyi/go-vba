# Repeated Do precondition faults inside For Each

Date: 2026-12-05

## Change

Added `TestOnErrorResumeRearmsDoPreConditionInsideForEachAfterRepeatedFault`.

The test creates a two-item object-backed For Each enumerator. The first Do precondition fails; the handler's first Resume retries it and faults again; the second handler invocation repairs the divisor and resumes successfully.

The assertions verify:

- The handler is entered twice for the repeated condition fault.
- The Do body executes exactly once (no replay during failed retries).
- The existing For Each enumerator is retained and created once.
- The completed execution leaves no stale loop continuation.

## Validation

Committed but not locally executed. Recent GitHub Actions failures have occurred before runner allocation, so this is not evidence of a Go test failure and does not establish a passing test.

## Continuation model observations

The current implementation composes closures through `pushLoopContinuation`. Repeated condition faults re-arm the innermost continuation. This test adds regression coverage before any refactor to explicit continuation frames; it does not itself change runtime behavior.

## Next

Audit all continuation registration and consumption points, especially how nested continuation closures are composed and cleared on successful Resume, Resume Next, GoTo, procedure return, and a second error-handler entry. Introduce typed frames only after those lifecycle invariants are captured by tests.

## Additional mixed Resume / Resume Next coverage

Added `TestOnErrorResumeNextAfterRepeatedDoPreConditionFaultInsideForEach`.

The first handler invocation uses plain Resume and deliberately leaves the divisor invalid, forcing the retried Do precondition to fault again. The second handler invocation uses Resume Next. The test checks that the failed inner Do is skipped, the outer For Each finishes without restarting its object enumerator, no Do body side effect occurs, and no stale loop continuation remains.

Test commit: `3ebeb80`. This test is committed but not locally executed.
