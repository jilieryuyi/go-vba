# GoSub procedure-scope regression — 2026-12-06

## Change

Added `internal/interpreter/gosub_procedure_scope_test.go` with a source-to-interpreter regression for a caller that has an active GoSub continuation and invokes a child procedure containing `Return` without its own `GoSub`.

The expected behavior is:

- The child `Return` raises VBA runtime error 3 (`Return without GoSub`).
- The caller's `On Error Resume Next` handles the child error.
- The caller continues inside its GoSub target.
- The caller's own `Return` still consumes the caller's pending continuation and resumes after the original GoSub.
- `Err.Number` remains 3 for inspection after recovery.

This locks down the activation boundary: a GoSub return address belongs to the executing procedure activation and must not be consumed by a called procedure.

## Verification

The regression is committed in `44fd170e`. It has not been executed locally. The latest Actions run for the preceding commit (`47612838447`) failed in both Go 1.23 jobs with `steps=null` and `logs_url=null`; this is not evidence of a source-level test failure or a pass. The new commit will trigger a fresh workflow, whose jobs must be inspected before claiming verification.

## Next

1. Verify the new regression on an allocated Go 1.23 runner.
2. Add the complementary nested-call case where both caller and callee execute their own nested GoSub/Return pairs.
3. Audit GoSub/Return interaction with errors raised in nested blocks and with Resume/Resume Next continuation replay.


## Follow-up coverage

- Added `TestNestedGoSubStacksAreIsolatedAcrossProcedureCalls` in commit `6c1a09a8`.
- The caller and callee each execute a GoSub/Return pair. The test asserts that the callee returns to its own continuation first, then the caller returns to the statement after its own GoSub.
- This complements the error-3 case: one test checks isolation under an invalid child Return; the other checks normal nested unwinding.
- Validation remains pending because the repository's Actions runs currently fail before exposing job steps or logs (`steps=null`, `logs_url=null`). No local Go execution was performed in this session.


## Resume Next within a GoSub target

- Added `TestResumeNextInsideGoSubPreservesReturnAddress` in commit `cae2e509`.
- The test raises a trappable error from inside the GoSub target, verifies Resume Next executes the following statement, then verifies Return still resumes after the original GoSub.
- It also checks that `Err.Number` remains available as 701 after control reaches the completion label.
- This is regression coverage only; no local Go test run was available, and the latest Actions runs fail without exposing runner steps or logs.


## Resume <label> within GoSub

- Added `TestResumeLabelInsideGoSubPreservesReturnAddress` in commit `fc0df093`.
- The test raises an error in a GoSub target, transfers from the active error handler to a recovery label with `Resume Recovery`, and checks that `Return` at that recovery label still resumes after the original GoSub.
- Assertions cover handler entry, recovery execution, caller continuation, and retained `Err.Number`.
- This extends the matrix beyond Resume Next to explicit Resume-label control transfer. It remains unverified until CI actually executes the test.


## Handler re-entry while a GoSub continuation is pending

- Added `TestHandlerReentryInsideGoSubPreservesReturnAddress` in commit `2b2187df`.
- The GoSub target raises two independent errors. Each error enters the same procedure-level handler, which uses `Resume Next`.
- The regression asserts both continuation segments execute, the handler is entered twice, and the eventual `Return` resumes after the original GoSub.
- This is test coverage only; no successful CI execution has yet verified it.


## GoSub recovery nested inside For

- Added `TestResumeNextInsideGoSubNestedInForPreservesBothContinuations` in commit `7dcb8b37`.
- The test places a GoSub/Return pair inside a two-iteration For body. Each GoSub target raises a trappable error; the procedure-level handler uses Resume Next.
- Assertions require the resumed GoSub target to finish, Return to continue the same loop iteration, and the For loop to advance normally. Handler and worker counts must both equal two.
- This is a high-value interaction regression. It has not been executed successfully in CI; inspect the runner logs before treating it as verified.


## GoSub recovery nested inside For Each

- Added `TestResumeNextInsideGoSubNestedInForEachPreservesEnumerator` in commit `af7f03d0`.
- The test places a GoSub target in a For Each loop over a three-element Variant array. Each target raises a trappable error; the handler uses Resume Next.
- Assertions require all three enumerated items to be processed exactly once, each GoSub target to resume and return to the same iteration, and the final sum to equal 10.
- This covers the enumerator continuation in addition to the GoSub return address. It remains unverified until a successful CI run executes it.


## Do While body-local GoSub coverage and continuation review

- Added `TestGoSubInsideDoWhileUsesBodyLocalReturnAddress` in commit `a705f717`. It exercises three Do While iterations, with GoSub/Return labels scoped to the loop body, and checks that each Return resumes the correct iteration.
- Reviewed `EvaluationContext.Execute` and the loop executors in `internal/interpreter/context.go`. Each Execute invocation currently owns a local GoSub return-address stack, while Resume recovery can re-execute nested statement tails in a new Execute invocation. This makes the interaction between a pending GoSub Return and a fault-handler round trip a separate lifecycle problem; the existing tests should not be treated as proof that this case is correct.
- No runtime change was made in this pass: moving the stack to shared context state without preserving label-frame identity and return continuations could cause cross-procedure or cross-block Return leakage. The next implementation step is to model GoSub frames with an owning execution frame and a resumable return continuation, then test nested loop and handler re-entry cases.
- CI for the preceding For Each test commit reported failure, but the GitHub Jobs endpoint returned no steps or logs. The actual failing stage remains unknown; do not mark the regression matrix as passing.


## GoSub return-frame loss across nested Resume recovery (confirmed by control-flow inspection)

- A concrete gap is now identified in the current design: `Execute` owns `goSubReturnStack` as a local `[]int`. When a nested loop-body `Execute` returns `resumeContinuationError`, that local stack is not included in the error payload.
- The loop recovery closure later replays the saved statement tail through a fresh `Execute(continuation)`. A `Return` in that replay therefore has no matching GoSub return address, even though it belongs to a GoSub started by the suspended body frame.
- This is stronger than a general lifecycle concern: the For Each regression added in commit `af7f03d0` exercises precisely this sequence (fault in GoSub target, Resume Next, then worker tail and Return). It must be executed before being considered valid; the current Actions endpoint still provides no step logs.
- Do not paper over this by making the integer stack global. Its entries are PCs relative to a particular statement slice and label table, so sharing it across Execute calls would create invalid return targets and possible cross-block leakage.
- Required design: represent a GoSub return as an owning execution-frame continuation (the remaining statement stream plus label/loop context needed to resume), and carry that frame through `resumeContinuationError` and loop continuation replay. Add nested GoSub and repeated-handler tests before migrating the execution loop.
- No runtime implementation change in this pass; the next code change should address this return-frame model as a cohesive refactor, not an unsafe local patch.


## GoSub return-frame preservation implementation

- Runtime change committed as `c7b02ee4` in `internal/interpreter/context.go`.
- Replaced the local integer-only GoSub return stack entries with `goSubReturnFrame`, which retains the owning statement stream, a snapshot of its label namespace, and the return PC. A Return restores that exact stream and label map, so the PC is not interpreted against a replayed continuation slice.
- Extended `resumeContinuationError` and `resumeExecutionState` to carry suspended GoSub frames. Resume Next/Resume Label restore them, and loop continuation replay passes them into the next Execute invocation through a one-shot pending-frame handoff.
- The existing For Each + GoSub + Resume Next regression is the primary scenario for this change. This is an initial implementation and has not been locally compiled or tested in this environment.
- GitHub Actions run `47614302435` reports Failure for both Test (Go 1.23) and Windows native Automation (Go 1.23), but the Jobs API returned no steps or log URLs. The cause is unknown; do not claim the change passes CI.
- Follow-up review must verify pending-frame cleanup on all early exits, nested loop continuation composition, procedure activation isolation, and repeated Resume/handler re-entry. In particular, ensure the one-shot pending frame handoff cannot be consumed by an unrelated nested Execute.


## Nested GoSub frame regression coverage

- Added `TestResumeNextInsideNestedGoSubFramesInForEach` in `internal/interpreter/gosub_procedure_scope_test.go`.
- The scenario nests two GoSub calls inside a For Each body, raises a trappable error in the innermost target, resumes with Resume Next, and checks that both Return statements restore their respective continuation points without restarting enumeration.
- Commit: `e510d8ef`.
- GitHub Actions run `47614458707` reports Failure for both Go 1.23 jobs; the Jobs API again exposes neither step details nor logs. The test has not been independently executed here.
- The remaining implementation risk is the temporary context-level `pendingGoSubFrames` handoff used while replaying loop continuations. Review whether it can be consumed by an unexpected nested Execute before the intended continuation starts; a future refactor should make the handoff explicit in the continuation invocation rather than ambient context state.
