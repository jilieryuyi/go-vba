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

The test commit triggered workflow run `47626018504` (run 10225). Both `Test (Go 1.23)` and `Windows native Automation (Go 1.23)` jobs concluded `failure`, but the Jobs API returned `steps=null` and `logs_url=null` for both jobs. Therefore there is no actionable compiler or test output, and this result does **not** establish that the source failed to compile or that tests executed. No local Go test execution was available. The regression remains **unverified**.

## Next

Extend the same matrix to indexed Property Let/Set accessors and mixed named/positional index arguments. Then run the focused tests and full suite on an actionable Go 1.23 runner.
