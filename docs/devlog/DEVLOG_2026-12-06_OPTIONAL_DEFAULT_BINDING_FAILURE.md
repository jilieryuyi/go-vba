# Optional parameter default evaluation failure

## Regression

Added `TestOptionalDefaultEvaluationErrorDoesNotEnterCalleeOrLeakFrame` in `internal/interpreter/procedure_optional_default_binding_error_frame_test.go`.

The call supplies a ByRef scalar argument but omits an Optional ByVal argument whose declaration default invokes a Function that raises error 717. The callee body would mutate the ByRef scalar.

The test checks that:
- default evaluation error is handled by the caller's `On Error Resume Next`;
- the explicit ByRef target remains unchanged and caller execution continues;
- the callee body is not entered;
- Err number, description, and source are retained;
- caller variables/module and procedure execution frame state are restored.

## Boundary

This exercises failure during Optional-default binding after explicit argument evaluation but before callee frame entry. It is distinct from a failure while evaluating a later explicit argument.

## Verification

Test commit: `19f5dce4`. Test source was fetched back from GitHub for inspection, but it has not been executed. No local Go test, gofmt, or vet result is available.
