# Procedure argument-binding failure and caller-frame restoration

## Regression

Added `TestLaterArgumentEvaluationErrorDoesNotEnterCalleeOrLeakFrame` in `internal/interpreter/procedure_argument_binding_error_frame_test.go`.

The caller invokes a procedure with:
- first argument: a ByRef variable, whose cell is resolved during binding;
- second argument: a Function call that raises error 716 while its expression is evaluated.

The callee body would mutate the ByRef target, so the test verifies that the target remains unchanged and the caller can continue under `On Error Resume Next`. It also checks Err metadata, caller variable environment restoration, call/execution depth, and error-handler state.

## Semantics covered

Argument binding is completed before entering the callee procedure frame. A failure while evaluating a later argument must not execute the callee body or leave an earlier ByRef binding active as a write-through operation.

## Verification

Test commit: `397ee687`. The regression is committed but not executed. No local Go test, gofmt, or vet execution is available. Check Actions for actual runner execution before claiming it passes.
