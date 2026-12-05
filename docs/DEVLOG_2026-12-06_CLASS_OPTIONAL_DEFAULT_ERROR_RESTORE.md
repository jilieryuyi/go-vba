# Class Optional-default error-path restoration — 2026-12-06

## Change

Extended `TestClassOptionalDefaultRestoresInstanceAfterNestedMethodCall` in `internal/interpreter/class_arguments_test.go`.

The fixture now also declares `FailingDefault(Optional fallback As Long = ReadSeed() / 0)`. The test invokes it and requires a runtime error, then verifies that the shared EvaluationContext has returned to its root environment: root variables, no current module, and no current object. It also verifies that the caller's shadowing `seed` remains 7.

This exercises the defer-based frame restoration when evaluation of an omitted class Optional default fails after entering the class instance's scope.

## Verification

- Test commit: `b1cc9a8ebd772c80cfeec903254ba83d4313eebc`.
- CI execution is checked separately. No local test execution is claimed.
