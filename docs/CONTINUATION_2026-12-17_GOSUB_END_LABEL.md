# MS-VBAL §5.4.2.14 — GoSub target at procedure end-label

- The specification states that when a GoSub target is the lexically enclosing procedure's end-label, execution of the current procedure immediately completes. It must not restore the suspended GoSub caller continuation.
- Fixed the borrowed procedure-scope execution path: reaching the end of that stream without Return now emits an internal procedure-completion signal. The signal is explicitly propagated through nested execution frames instead of being treated as a trappable VBA runtime error (for example by `On Error Resume Next`). The procedure invocation consumes it as normal completion, allowing its caller to continue.
- Added `TestGoSubToProcedureEndLabelCompletesCurrentProcedure` and `TestOnGoSubToProcedureEndLabelCompletesCurrentProcedure` to `internal/interpreter/gosub_procedure_scope_test.go`. Both issue the branch from a nested If block with `On Error Resume Next` enabled, prove statements after the branch and after the nested block do not execute, and prove the external caller resumes. Kept all GoSub tests in the GoSub test module.
- Protocol source: https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/492e1f84-c47f-40ef-819f-f1d23e475c91
- Validation: this change has not yet been executed by a functioning CI runner. Do not claim the test passes until the Go test runner executes it.

## Procedure end-label GoTo coverage

- Added `TestGoToAndOnGoToToProcedureEndLabelCompleteProcedure` to the existing `internal/interpreter/gosub_procedure_scope_test.go`.
- Covers direct `GoTo` and computed `On 1 GoTo` from a nested If body to the procedure's optional end-label.
- Verifies statements after the branch and after the nested block are skipped, the external caller resumes, and the execution-depth counter is restored.
- No separate test file or runtime change was needed: procedure invocation already appends the optional end-label to its private statement stream, and the existing jump signal correctly reaches that terminal label.
- Validation: awaiting CI execution; do not infer test success from the commit.

## GoTo out of For Each coverage

- Added `TestGoToOutOfForEachClosesEnumeratorAndSkipsRemainingElements` to the existing `internal/interpreter/foreach_test.go`.
- Covers direct `GoTo`, computed `On 1 GoTo`, and a GoTo nested in an If body.
- Asserts that only the current element is visited, the loop tail and later elements are skipped, the external label executes, and the host enumerator is closed exactly once.
- The existing runtime path already propagates the jump and closes a host enumerator before leaving For Each; this change adds regression coverage without altering runtime behavior.
- CI run `50073936831` failed before exposing any job steps; execution of Go tests remains unverified.
