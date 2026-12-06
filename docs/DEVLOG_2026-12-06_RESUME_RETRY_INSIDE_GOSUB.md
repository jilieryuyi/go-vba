# 2026-12-06 — repeated Resume retry inside GoSub

## Change

Added `TestResumeRetryReentersHandlerInsideGoSubAndReturnsOnce` in `internal/interpreter/gosub_resume_retry_reentry_test.go`.

The procedure calls a GoSub target whose division statement initially fails. The first handler invocation uses Resume without repairing the divisor, intentionally causing the same statement to fail again. The handler is re-entered; its second invocation repairs the divisor and retries. The target then reaches its tail and Return.

The test asserts two handler entries, the expected quotient, one target-tail execution, one return to the original call site, caller continuation, inactive handler state, clean procedure frames, and empty Resume/GoSub continuation state.

## Validation

The regression is committed. The current Actions jobs report failure but provide no usable step summaries/logs; this test has not been confirmed as executed or passing.

## Architecture boundary

The change tests VBA interpreter error and continuation semantics only. It does not add or duplicate an Office object model; Office integration remains reserved for the Host Adapter to the existing Go Office kernel.
