# On Error GoTo -1 versus On Error GoTo 0

Date: 2026-12-06

## Compatibility distinction

VBA's `On Error GoTo 0` disables the current procedure's enabled error-handler policy. `On Error GoTo -1` clears the current active error condition while preserving the configured handler policy. These forms must not be treated as synonyms; the latter is also not a VB.NET-only construct in the VBA compatibility surface targeted by this runtime.

## Regression coverage

Added two interpreter regressions in `internal/interpreter/on_error_test.go`:

- `TestOnErrorGoToMinusOneClearsActiveErrorButPreservesHandlerPolicy` raises an error, enters the handler, executes `On Error GoTo -1`, then checks that the active condition is cleared, Resume Next remains disabled, the named handler remains configured, and public `Err.Number` is zero.
- `TestOnErrorGoToZeroDisablesHandlerPolicy` exercises the same setup with `On Error GoTo 0` and checks that the active condition is cleared, Resume Next remains disabled, the handler policy is removed, and public `Err.Number` is zero.

## Validation

The tests have been committed but have not yet been observed executing on a GitHub Actions runner. Do not report them as passing until test-step logs are available.
