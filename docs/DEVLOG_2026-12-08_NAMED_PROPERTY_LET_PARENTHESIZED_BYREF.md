# 2026-12-08 — Named Property Let parenthesized/true ByRef separation

## Change

Added `TestPropertyLetNestedNamedParenthesizedAndTrueByRefSlotsStayDistinctOnResumeNext` to `internal/interpreter/property_let_set_resume_next_byref_integration_test.go`.

The indexed Property Let call supplies one parenthesized actual and one true ByRef actual using named arguments in reverse order. The setter forwards both formals through another procedure frame, again reordering by name. The forwarding procedure mutates both slots and raises error 787; the caller's Resume Next handler captures Err.Number and continues.

Expected caller value is 106: the parenthesized argument starts at 5 and is isolated in a temporary, while the true ByRef argument writes 5→6 to caller storage; caller continuation then adds 100. This exercises Property Let dispatch separately from the previously covered Property Set path.

The test also checks Err metadata, procedure-frame restoration, and handler cleanup.

## Commit

- Regression test: `e28b1c7c1df2448fb431c347628dc28c2fe28d39`

## Validation

No local Go execution was performed. Recent Actions runs fail before runner assignment (runner_id 0, zero steps). No gofmt, compile, focused/full test, race, vet, or Windows Automation pass is claimed.

## Next

Get a runner-backed execution path and run this focused test alongside the existing Property Let/Set ByRef integration suite before expanding the matrix further.
