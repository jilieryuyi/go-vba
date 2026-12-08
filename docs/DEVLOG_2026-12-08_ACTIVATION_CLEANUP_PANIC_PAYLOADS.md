# Procedure activation cleanup panic payload coverage

## Changes

Added `internal/interpreter/procedure_frame_cleanup_panic_payload_test.go` with two context-teardown regressions:

- A structured, non-error panic payload raised by an owned object's `Close` callback must remain available as `InterpreterCallbackPanicError.Value`.
- `panic(nil)` during activation cleanup must be converted into a retryable interpreter cleanup error rather than escaping or being mistaken for normal completion.

Both tests verify that the activation frame remains pending after the failed release and that a subsequent `EvaluationContext.Close` retries and completes the exact outstanding release.

The previous aggregate-failure fixture was also corrected to implement `CloneAutomationObjectReference`, ensuring the environment actually owns the object references under test.

## Validation

Tests have been authored but not executed locally. The GitHub Actions workflow has repeatedly failed before runner allocation; no passing result is claimed.
