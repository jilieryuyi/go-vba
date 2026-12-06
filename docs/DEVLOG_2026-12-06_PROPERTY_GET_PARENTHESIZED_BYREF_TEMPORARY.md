# Parenthesized ByRef temporary in indexed Property Get

Date: 2026-12-06

## Change

Added `TestIndexedPropertyGetParenthesizedByRefTemporaryStaysIsolatedOnError` in commit `e4bad0ed`.

The test enters a class indexed `Property Get` with a parenthesized argument, recursively forwards the accessor's ByRef formal through three procedure activations, mutates the temporary, and raises an error in the deepest activation. The caller handles the error with `On Error Resume Next`.

The expected contract is:

- The caller's original `indexValue` remains 40 because the parenthesized actual is an argument temporary.
- The failed property read does not overwrite the destination value.
- Caller execution continues after Resume Next.
- Err metadata remains observable.
- Procedure and error-handler frames return to their baseline state.

## Scope

This is a source-level interpreter regression test. It does not claim compatibility with every VBA parenthesization or argument-coercion case.

## Verification

No local Go test execution was available when this change was committed. The test is **not verified** until a Go 1.23 runner actually executes the test and reports its steps and result. A workflow failure with no allocated runner or no job steps is infrastructure evidence, not a test result.

## Next

Extend the same matrix to indexed Property Let/Set accessors and mixed named/positional index arguments. Then run the focused tests and full suite on an actionable Go 1.23 runner.
