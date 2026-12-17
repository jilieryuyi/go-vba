# MS-VBAL §5.4.2.14 — GoSub target at procedure end-label

- The specification states that when a GoSub target is the lexically enclosing procedure's end-label, execution of the current procedure immediately completes. It must not restore the suspended GoSub caller continuation.
- Fixed the borrowed procedure-scope execution path: reaching the end of that stream without Return now emits an internal procedure-completion signal. The procedure invocation consumes that signal as normal completion, allowing its caller to continue.
- Added `TestGoSubToProcedureEndLabelCompletesCurrentProcedure` to the existing `internal/interpreter/with_statement_test.go`. It issues GoSub from a nested If block, proves statements after GoSub and after the nested block do not execute, and proves the external caller resumes after the procedure returns.
- Protocol source: https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/492e1f84-c47f-40ef-819f-f1d23e475c91
- Validation: this change has not yet been executed by a functioning CI runner. Do not claim the test passes until the Go test runner executes it.
