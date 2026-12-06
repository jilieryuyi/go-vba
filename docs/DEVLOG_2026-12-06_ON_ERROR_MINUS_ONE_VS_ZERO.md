# On Error GoTo -1 versus On Error GoTo 0

Date: 2026-12-06

## Compatibility distinction

The Office VBA user-facing reference documents `On Error GoTo 0` as disabling the current procedure's error handler. The MS-VBAL language specification's grammar also admits `On Error GoTo -1` and states that an `On Error` statement resets the `Err` object. The syntax therefore cannot simply be dismissed as VB.NET-only, but the specification's summarized runtime rules do not spell out the `-1` branch as fully as the VB.NET reference does. This implementation keeps the two forms distinct: `GoTo 0` disables the handler policy; `GoTo -1` clears the active error condition and public `Err` state while retaining the configured label policy. Treat that `-1` policy behavior as an explicit compatibility point requiring differential Office VBA verification, not as a claim copied from VB.NET.

## Regression coverage

Strengthened the existing `TestOnErrorGoToMinusOneAllowsSameHandlerToHandleNextError` in `internal/interpreter/on_error_test.go` rather than keeping redundant standalone checks. After the first handler executes `On Error GoTo -1`, it raises a second error; the same configured handler must run again. The test now verifies the second error's `Err.Number`, `Err.Source`, and `Err.Description`, and confirms `Err` is cleared after successful `Resume Next`.

The existing `TestOnErrorGoToMinusOneClearsAndDisablesCurrentHandler` checks the state after an unhandled error unwinds out of its procedure activation. The existing `TestOnErrorGoToZeroInsideHandlerDisablesFurtherHandling` checks that `GoTo 0` disables further handling in that activation. These cover distinct points in the lifecycle and should not be conflated.

## Validation

The strengthened regression is committed in `cdde901e`. The preceding GitHub Actions run `47630634397` failed before exposing job steps (`steps: []` for both jobs); no test result is available. Do not report the regression as passing until test-step logs are available.


## References

- [Microsoft VBA On Error statement](https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/on-error-statement)
- [MS-VBAL 5.4.4.1 On Error Statement](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/e2561165-c99a-444b-8bc0-be60a196867a)
- [Visual Basic .NET On Error statement](https://learn.microsoft.com/en-us/dotnet/visual-basic/language-reference/statements/on-error-statement) — included only to distinguish the documented .NET semantics from the Office VBA compatibility target.
