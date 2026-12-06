# On Error GoTo -1 versus On Error GoTo 0

Date: 2026-12-06

## Compatibility distinction

The Office VBA user-facing reference documents `On Error GoTo 0` as disabling the current procedure's error handler. The MS-VBAL language specification's grammar also admits `On Error GoTo -1` and states that an `On Error` statement resets the `Err` object. The syntax therefore cannot simply be dismissed as VB.NET-only, but the specification's summarized runtime rules do not spell out the `-1` branch as fully as the VB.NET reference does. This implementation keeps the two forms distinct: `GoTo 0` disables the handler policy; `GoTo -1` clears the active error condition and public `Err` state while retaining the configured label policy. Treat that `-1` policy behavior as an explicit compatibility point requiring differential Office VBA verification, not as a claim copied from VB.NET.

## Regression coverage

Added two interpreter regressions in `internal/interpreter/on_error_test.go`:

- `TestOnErrorGoToMinusOneClearsActiveErrorButPreservesHandlerPolicy` raises an error, enters the handler, executes `On Error GoTo -1`, then checks that the active condition is cleared, Resume Next remains disabled, the named handler remains configured, and public `Err.Number` is zero.
- `TestOnErrorGoToZeroDisablesHandlerPolicy` exercises the same setup with `On Error GoTo 0` and checks that the active condition is cleared, Resume Next remains disabled, the handler policy is removed, and public `Err.Number` is zero.

## Validation

The tests have been committed but have not yet been observed executing on a GitHub Actions runner. Do not report them as passing until test-step logs are available.


## References

- [Microsoft VBA On Error statement](https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/on-error-statement)
- [MS-VBAL 5.4.4.1 On Error Statement](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/e2561165-c99a-444b-8bc0-be60a196867a)
- [Visual Basic .NET On Error statement](https://learn.microsoft.com/en-us/dotnet/visual-basic/language-reference/statements/on-error-statement) — included only to distinguish the documented .NET semantics from the Office VBA compatibility target.
