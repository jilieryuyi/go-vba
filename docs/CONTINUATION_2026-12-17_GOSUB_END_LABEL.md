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

## GoTo out of Do / While / With coverage

- Added `TestGoToOutOfDoAndWhileLoops` to the existing `internal/interpreter/with_loop_control_test.go`.
- Covers direct GoTo from Do While, computed On GoTo from While, and GoTo nested in If inside Do Until. Each case verifies that the loop tail is skipped, the external label runs, and execution state is restored.
- Added `TestGoToOutOfWithRestoresReceiverStacks` in the same existing test file. It verifies that a branch leaving With skips the remaining With body and restores both receiver stacks before subsequent statements.
- These are regression tests for existing signal-unwinding/deferred cleanup paths; no runtime behavior was changed in this pass.
- CI execution remains pending/unverified; no claim of passing tests is made.

## Procedure label static-validation coverage

- Added table-driven coverage in the existing `internal/interpreter/execution_frame_test.go` for missing targets in GoTo, GoSub, On GoTo, On GoSub, On Error GoTo, and Resume Label.
- Added positive coverage for case-insensitive references to labels nested in each supported lexical statement-block kind.
- Added an execution-level regression test proving that an unresolved GoTo inside an unreachable If branch is rejected before an earlier assignment can run. This verifies procedure preflight rather than only the helper in isolation.
- No runtime implementation change was made: the current frame index and preflight validator already implement these rules.
- CI runner status is checked separately; test execution must not be assumed from commit success.

## Procedure end-label namespace coverage

- Added tests in the existing `internal/interpreter/gosub_procedure_scope_test.go` verifying that an optional procedure end-label is indexed in the same case-insensitive namespace as labels in that procedure body.
- Added a cross-procedure isolation case: two separate procedures may use the same end-label name and each GoTo resolves only within its own activation.
- Added a negative case proving a body label cannot duplicate the optional end-label.
- No new test file was created. The procedure implementation appends the optional end-label to a private statement slice before frame indexing, so the existing duplicate-label validation is the enforcement point.

- Follow-up review corrected the test to read the declared side-effect variable through the interpreter's variable environment, matching the established test API.

## Resume Label nested-target runtime parity

- Found a runtime mismatch: procedure preflight and GoTo accepted labels nested in lexical blocks, but Resume Label only consulted the flat top-level label index. A valid nested Resume target therefore failed at runtime as "resume label not found".
- Updated Resume Label resolution to fall back to `nestedBranchTarget`, splice the remaining lexical statement stream into the current procedure frame, and rebuild the label index before transferring control.
- Added `TestResumeLabelTargetsNestedIfLabel` to the existing `internal/interpreter/gosub_resume_label_nested_frames_test.go`, covering handler dispatch, nested target execution, continuation after the containing If block, and frame/handler cleanup.
- CI still reports runner-level failures with no job steps; runtime tests have not been executed by Actions yet.

## Resume Label into stateful loop bodies

- Extended named Resume target resolution to check `findStatefulBranchTarget` before generic lexical tail splicing.
- When the target is inside a For/For Each body, Resume now selects the nearest enclosing For owner, executes the body tail from the label, and reports `ErrForLoopNotInitialized` at the implicit Next boundary. This matches the existing GoTo entry behavior and avoids treating a bypassed loop initializer as initialized state.
- Added `TestResumeLabelIntoForEachBodyRaisesErrorNinetyTwo` to the existing `gosub_resume_label_nested_frames_test.go`; no new test file was created.
- CI remains runner-level failure with no job steps, so these tests have not been executed in Actions.

## Resume Label into Do/While/With stateful blocks

- Found that stateful target discovery already identifies Do, While, and With owners, but named Resume only reconstructed For/For Each owners. The fallback lexical splice could discard a With receiver and the owning loop continuation.
- Named Resume now reuses `statefulLoopBodyTailAtLabel` to rebuild the owning Do/While/With statement around the target tail. This preserves nested With receiver evaluation and loop structure, then resumes the procedure stream after the original owner.
- Added `TestResumeLabelIntoWithBodyRestoresReceiver` to the existing `gosub_resume_label_nested_frames_test.go`, asserting leading-dot member access, execution after With, and receiver-stack cleanup.
- CI remains runner-level failure with no job steps; tests are not yet confirmed executed.

## Nested GoSub error-handler reset coverage

- Added `TestOnErrorGoToMinusOneInsideNestedGoSubPreservesReturnFrames` to the existing `internal/interpreter/gosub_procedure_scope_test.go`.
- The first fault occurs in an inner GoSub target; the procedure-level handler executes `On Error GoTo -1` and `Resume Next`, after which the inner Return must restore the outer GoSub continuation.
- A second fault in the outer target verifies that the configured handler remains enabled after the reset. The test also checks both Return operations, caller continuation, and cleanup of handler/GoSub/execution-frame state.
- No new test file was created. Validation is pending: the repository Actions runner has recently failed before allocating runners, so test success must not be assumed until a Go test job actually executes.

## Callee handler disable after GoSub recovery

- Added `TestCalleeDisablesHandlerAfterGoSubRecoveryAndPropagatesNextError` to the existing `internal/interpreter/gosub_procedure_scope_test.go`.
- The callee handles an initial error raised inside a GoSub target, disables its own handler with `On Error GoTo 0`, and resumes after the failing statement. The GoSub target must still execute its tail and Return to the caller continuation.
- A subsequent callee error must bypass the disabled callee handler and propagate to the caller's independently configured handler. Assertions cover both error numbers, continuation ordering, and complete frame cleanup.
- No new test file was added. Automated execution remains unverified until the Actions runner executes test steps.

## Numeric statement-label identity and duplicate validation

- Added `TestProcedureLabelsRejectZeroPaddedNumericAliasesBeforeExecution` to the existing `internal/interpreter/on_error_test.go`.
- Covers duplicate numeric labels whose textual spellings differ only by leading zeroes (`10`/`010`), including a duplicate across a nested If body, and the zero-valued alias (`0`/`000`).
- Verifies duplicate detection occurs before any statement executes and leaves execution/call frames clean.
- The current label-key implementation canonicalizes decimal digit strings by numeric value; this test locks that invariant into the interpreter regression suite. No new test file was created.
- CI must still execute the Go test job before this behavior can be marked verified in an external VBA compatibility matrix.

## Do Until postcondition Resume Next symmetry

- Added `TestOnErrorResumeNextSkipsDoUntilPostConditionAndLeavesLoop` to the existing `internal/interpreter/on_error_test.go`.
- Completes the post-test Do condition pair: when the `Loop Until` expression faults, `Resume Next` skips that condition, exits the loop without another body iteration, and continues after the loop.
- Asserts body/tail execution counts, handler count, continuation cleanup, and execution-frame cleanup.
- No new test file was created and no runtime change was needed for this coverage increment.
- Validation: commit creation is not evidence that Go tests passed; await an Actions run that actually executes the test job.

## Do Until precondition Resume Next symmetry and fixture correction

- Added `TestOnErrorResumeNextSkipsDoUntilPreConditionAndLeavesLoop` to the existing `internal/interpreter/on_error_test.go`.
- Covers a fault in the pre-test `Do Until` condition: `Resume Next` skips the failed condition, does not enter the body, and continues after the loop.
- Asserts zero body executions, one handler execution, continuation cleanup, and execution-frame cleanup.
- Corrected the post-test Do Until fixture to use actual Go newline escapes rather than literal backslash-n text.
- No new test file was added. GitHub Actions continues to report job-level failure without accessible step/log details; successful execution remains unverified.

## Do While precondition Resume Next symmetry

- Added `TestOnErrorResumeNextSkipsDoWhilePreConditionAndLeavesLoop` to the existing `internal/interpreter/on_error_test.go`.
- Covers a runtime fault in the pre-test `Do While` condition; `Resume Next` skips the failed condition, bypasses the loop body, and continues after the loop.
- Asserts that the body is never entered, the handler runs once, and recovery/loop/execution-frame state is fully cleared.
- No new test file was created. The CI workflow defines Linux and Windows test jobs, but recent run metadata exposes no step details or log URLs; validation remains unconfirmed until a successful run or retrievable diagnostics are available.

## Do Until Resume retry inside For Each

- Added `TestOnErrorResumeRetriesDoUntilPreConditionInsideForEach` to the existing `internal/interpreter/on_error_test.go`.
- Completes the precondition retry symmetry for `Do Until` nested in a `For Each`, complementing the existing `Do While` retry case.
- The test repairs the divisor in the handler, executes `Resume`, verifies the original enumerator is acquired only once, and checks that loop/retry/continuation and procedure-frame state is released.
- No additional test file was created. The latest GitHub Actions runs still fail at job level without retrievable job logs; this change is awaiting executable CI confirmation.

## Do Until Resume Next skip inside For Each

- Added `TestOnErrorResumeNextSkipsDoUntilPreConditionInsideForEach` to the existing `internal/interpreter/on_error_test.go`.
- Covers a failing `Do Until` precondition nested in `For Each`: `Resume Next` skips the failed loop, continues at the next enumerated element, and does not reacquire the enumerator.
- Asserts both elements are visited, the loop body is never entered, the handler runs once per element, and all continuation/execution-frame state is cleared.
- No new test file or runtime change. GitHub Actions remains job-level failure with no retrievable logs, so CI execution is not confirmed.

## Do Until postcondition Resume inside For Each

- Added `TestOnErrorResumeRetriesDoUntilPostConditionInsideForEach` to the existing `internal/interpreter/on_error_test.go`.
- Covers a fault in the `Do Until` postcondition nested inside `For Each`. The handler repairs the divisor and uses plain `Resume`.
- Asserts the postcondition is retried without repeating the completed loop body, the next collection element is still visited, the enumerator factory is called once, and continuation/execution-frame state is cleared.
- This complements the existing `Resume Next` postcondition case and the precondition retry/skip cases; no new test file or runtime change.
- CI for the preceding commit was still queued at the last check; this commit's validation is pending.

## Do Until postcondition Resume Next inside For Each

- Added `TestOnErrorResumeNextSkipsDoUntilPostConditionInsideForEach` to the existing `internal/interpreter/on_error_test.go`.
- Covers a faulting `Loop Until` postcondition within a `For Each`; `Resume Next` skips the failed postcondition/loop and continues with the next collection element.
- Asserts the completed body is not repeated, both elements are visited, the enumerator factory runs once, and recovery/execution-frame state is cleared.
- Completes the explicit Do Until precondition/postcondition × Resume/Resume Next cases inside a single For Each. No runtime change or new test file.

## Resume Label exits an active For Each

- Added `TestOnErrorResumeLabelExitsForEachAndDiscardsEnumeratorContinuation` to `internal/interpreter/on_error_test.go`.
- Exercises a runtime failure in the first `For Each` element followed by `Resume Done`, where the target is outside the collection loop.
- Asserts execution does not advance to later elements, the target statement executes once, and loop/retry/GoSub continuation plus execution-frame state is cleared.
- The fixture uses an assignment statement for the failing division, matching executable VBA statement syntax. No new test file or runtime change.
- CI remains subject to the previously observed job-level failures; no successful execution is claimed.

## Resume Label exits nested For Each loops

- Added `TestOnErrorResumeLabelExitsNestedForEachLoops` to the existing `internal/interpreter/on_error_test.go`.
- Raises a runtime error in the innermost collection loop and resumes to a label after both outer and inner `For Each` blocks.
- Asserts neither loop advances to another element, each enumerator factory is created once, the destination executes once, and all continuation/GoSub/execution-frame state is cleared.
- No runtime change and no new test file. CI validation is pending.

## Resume Label abandons GoSub from For Each

- Added `TestOnErrorResumeLabelExitsForEachAndAbandonsGoSub` in the existing interpreter error-recovery test file.
- A fault in a GoSub called from a For Each body resumes to a label after the loop and GoSub, verifying that neither the enumerator nor the GoSub return address is resumed.
- Checks single-iteration behavior, single enumerator initialization, target execution, and cleanup of GoSub/loop/retry continuation and execution-frame state.
- No runtime change and no additional test file.

## Err.LastDllError reset semantics

- Corrected the previous interpretation: MS-VBAL specifies that the Err object is reset by every `On Error` statement and every `Resume` statement; `Err.Clear` clears all Err properties.
- Updated `errState.clear` so these shared reset paths also clear the public `LastDllError` value. `clearAll` now delegates to the same complete reset.
- Added `TestErrLastDllErrorResetByOnErrorAndResume` and consolidated `TestErrClearResetsPublicPropertiesButPreservesLastRaisedError` into `internal/interpreter/err_object_test.go`.
- Added `TestErrReadOnlyPropertiesRejectAssignment` for case-insensitive reads and rejected writes to the read-only `Err.Erl` and `Err.LastDllError` properties.
- Kept `lastRaisedNumber` and `lastRaisedDescription` as internal history for the VBA `Error()` function; clearing the public Err object does not discard that history.
- Protocol references: [MS-VBAL On Error](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/e2561165-c99a-444b-8bc0-be60a196867a), [MS-VBAL Resume](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/00439540-cf97-451d-9f20-7856d4d98c9b), and [Err.Clear](https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/clear-method-visual-basic-for-applications).
