# With receiver cleanup failure under On Error Resume Next

Date: 2026-12-11

Added `TestWithReceiverCleanupFailureUnderResumeNextContinuesAndRetries` in `internal/interpreter/with_statement_test.go`.

The regression acquires a class Property Get receiver that owns a Host object-reference lease, injects one failure in the receiver's Release callback, and executes a valid leading-dot member assignment under `On Error Resume Next`.

It asserts that:
- the With body runs and mutates the receiver before scope cleanup;
- the cleanup failure is handled by Resume Next and the following statement executes;
- the failed receiver lease remains represented by exactly one pending Variant cleanup obligation;
- the With stacks and execution/call depths are balanced after continuation; and
- `EvaluationContext.Close` retries the retained cleanup and balances the lease counters.

This covers the interaction between VBA error continuation and retryable Host ownership cleanup. It does not claim that the test has passed.

## Validation

The test was committed but has not been executed locally. GitHub Actions has recently failed before exposing job steps or logs; check the workflow run for this commit and do not infer a test result from a non-diagnostic runner failure.
