# Required-parameter preflight side-effect coverage — 2026-12-06

## Change

Added `TestMissingRequiredParameterDoesNotEvaluateSuppliedArguments` to `internal/interpreter/argument_binding_integration_test.go`.

The procedure requires two arguments, but the call supplies only one expression with a visible side effect (`NextValue()`). The call must fail during structural argument planning with `runtime.ErrArgumentNotOptional`; the counter must remain zero.

This verifies that required-slot validation is performed before evaluating supplied argument expressions, not merely that the pure planning helper returns an error. It protects the source-level call boundary against side effects from malformed calls.

## Verification

- Test commit: `994d01285a57f0e6b8414d51e904f8417955378c`.
- Latest test workflow: `47541802582`; both jobs failed before runner allocation (`runner_id=0`, zero steps).
- No local test execution is claimed.
