# On Error GoTo -1 versus On Error GoTo 0

Date: 2026-12-06

## Compatibility distinction

The Office VBA user-facing reference documents `On Error GoTo 0` as disabling the current procedure's error handler. The MS-VBAL language specification's grammar also admits `On Error GoTo -1` and states that an `On Error` statement resets the `Err` object. The syntax therefore cannot simply be dismissed as VB.NET-only, but the specification's summarized runtime rules do not spell out the `-1` branch as fully as the VB.NET reference does. This implementation keeps the two forms distinct: `GoTo 0` disables the handler policy; `GoTo -1` clears the active error condition and public `Err` state while retaining the configured label policy. Treat that `-1` policy behavior as an explicit compatibility point requiring differential Office VBA verification, not as a claim copied from VB.NET.

## Regression coverage

The compatibility regressions live in `internal/interpreter/on_error_test.go` and `internal/interpreter/err_object_test.go`:

- `TestOnErrorGoToMinusOneAllowsSameHandlerToHandleNextError` verifies that `On Error GoTo -1` clears the active error and permits the still-configured procedure handler to handle a second error. It checks the second error's `Err.Number`, `Err.Source`, and `Err.Description`, then checks cleanup after `Resume Next`.
- `TestOnErrorGoToMinusOneResetsActiveErrorAndRetainsPolicy` independently exercises handler re-entry in the `Err` object test suite.
- `TestOnErrorGoToZeroInsideHandlerDisablesFurtherHandling` verifies that `GoTo 0` disables further handling in that activation.
- `TestErrClearResetsPublicPropertiesButPreservesLastRaisedError` and related lifecycle tests distinguish the public `Err` properties from `Error()`'s last-raised record.

A transient assertion-placement mistake in commit `cdde901e` put the two metadata assertions in the unrelated nested-handler test. Commit `bdb3e83c` moves them into the intended `GoTo -1` test and removes the redundant appended tests. The corrected diff was inspected; CI has not yet run Go steps, so compilation and execution remain unverified.

## Validation

The strengthened regression is committed in `cdde901e`. The preceding GitHub Actions run `47630634397` failed before exposing job steps (`steps: []` for both jobs); no test result is available. Do not report the regression as passing until test-step logs are available.


## References

- [Microsoft VBA On Error statement](https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/on-error-statement)
- [MS-VBAL 5.4.4.1 On Error Statement](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/e2561165-c99a-444b-8bc0-be60a196867a)
- [Visual Basic .NET On Error statement](https://learn.microsoft.com/en-us/dotnet/visual-basic/language-reference/statements/on-error-statement) — included only to distinguish the documented .NET semantics from the Office VBA compatibility target.
