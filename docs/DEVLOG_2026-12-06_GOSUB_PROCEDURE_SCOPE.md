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
