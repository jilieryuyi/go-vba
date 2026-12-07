# 2026-12-07 — GoSub + nested Property Get/Let Resume retry

## Coverage added

Added `internal/interpreter/gosub_nested_property_resume_retry_test.go` with `TestGoSubResumeRetriesNestedPropertyGetLetAssignment`.

The caller procedure enters a GoSub target, evaluates a source object's Property Get, and assigns the result through a sink object's Property Let. The first setter attempt raises a trappable error. The caller-level `On Error GoTo` handler executes bare `Resume`.

The regression asserts that Resume retries the complete assignment statement: the source getter executes again, the setter is entered again, and the second getter result is committed. It also verifies that the suspended GoSub Return address survives the nested accessor error and is consumed exactly once.

Expected observable state:

- caller handler count: 1
- source getter attempts: 2
- sink setter attempts: 2
- sink stored value: 20 (the second getter result)
- GoSub worker tail: 1
- statement after GoSub: 1
- procedure, handler, Resume continuation, and GoSub frame state: fully restored/empty

## Verification

Commit: `a8119320`. No Actions run was returned for this commit at the time of this update. The regression is committed but not yet executed by a Go runner. Do not claim gofmt, compilation, focused tests, full tests, race, vet, or Windows native Automation passed.


## Additional coverage: For Each ByRef writeback inside GoSub

Added internal/interpreter/gosub_foreach_writeback_resume_test.go with TestResumeRetriesForEachWritebackInsideGoSub (commit 7e9d7b72).

The GoSub target owns a For Each loop whose Host-backed control variable rejects its first writeback. The procedure-level handler performs bare Resume. Assertions verify that the same yielded value is retried, the loop then consumes the remaining element, and the suspended GoSub Return address is neither lost nor consumed twice.

Expected state: write attempts [2, 2, 3], worker visits 2, worker total 5, worker tail 1, handler count 1, post-GoSub count 1, and no residual procedure/Resume/GoSub frames.

This is committed regression coverage only; no successful Go runner or formatting result is available yet.


## Resume Next: skip failed writeback inside GoSub

Added TestResumeNextSkipsForEachWritebackInsideGoSub in internal/interpreter/gosub_foreach_writeback_resume_test.go (commit 1febb88e). The first yielded element's Host-backed control-variable writeback fails; Resume Next must abandon only that element, continue the same enumerator with the next element, finish the loop, and preserve the GoSub Return frame.

Expected write attempts [2, 3], worker visits 1, worker total 3, worker tail 1, handler count 1, post-GoSub count 1, and no residual procedure/Resume/GoSub frames. This complements the bare Resume retry test in the same file. It is committed regression coverage; no Go runner result is claimed.


## Nested For Each + GoSub + Property Let under Resume Next

Added `TestResumeNextInsideGoSubPreservesNestedForEachAroundPropertyLetFault` in `internal/interpreter/gosub_nested_foreach_resume_next_test.go` (commit `601aeabc`). Two live object-backed enumerators surround a GoSub worker that performs a Property Get/Let assignment. The first Property Let raises a trappable error; the procedure-level handler executes `Resume Next`.

The regression expects four worker entries and four GoSub returns, but only three worker tails because the failing assignment statement is skipped. Both outer and inner enumerators are created only once per their lexical loop (1 outer, 2 inner), and the later successful setter stores the final getter value. It also checks Err metadata and complete cleanup of procedure, handler, loop, and GoSub recovery state. This is committed test coverage; no local Go runner is available and no passing result is claimed.


## Nested For Each + GoSub + Property Let under Resume Next

Added `TestResumeNextInsideGoSubPreservesNestedForEachAroundPropertyLetFault` in `internal/interpreter/gosub_nested_foreach_resume_next_test.go` (commit `601aeabc`). Two live object-backed enumerators surround a GoSub worker that performs a Property Get/Let assignment. The first Property Let raises a trappable error; the procedure-level handler executes `Resume Next`.

The regression expects four worker entries and four GoSub returns, but only three worker tails because the failing assignment statement is skipped. Both outer and inner enumerators are created only once per their lexical loop (1 outer, 2 inner), and the later successful setter stores the final getter value. It also checks Err metadata and complete cleanup of procedure, handler, loop, and GoSub recovery state. This is committed test coverage; no local Go runner is available and no passing result is claimed.


## Repeated Resume across nested For Each + GoSub + Property Get/Let

Added `TestResumeRetriesRepeatedPropertyLetFaultInsideNestedForEachGoSub` in `internal/interpreter/gosub_nested_foreach_resume_next_test.go` (commit `cd934acf`). The first two Property Let attempts raise trappable errors; the caller-level handler uses bare `Resume` each time. The test verifies that the entire assignment is re-evaluated (getter and setter each run six times across four loop elements), while statements before the fault are not replayed (`workerVisits` remains four), and the worker tail/GoSub return execute once per element.

Both object-backed enumerators must remain live (one outer enumerator, two inner enumerators), and all procedure/handler/Resume/GoSub state must be restored after the third setter attempt succeeds. This is committed regression coverage; no successful Go runner or CI result is claimed.


## Mixed Resume then Resume Next in nested GoSub loops

Added `TestResumeThenResumeNextAcrossRepeatedPropertyLetFaultInsideNestedForEachGoSub` in `internal/interpreter/gosub_nested_foreach_resume_next_test.go` (commits `f0fd1623`, `6addcdc9`, and tail-count correction `8b1a00de`). The first Property Let failure is retried with bare `Resume`; the second failure is skipped with `Resume Next`. This checks that the retry continuation can be consumed before a later skip continuation is applied, without losing either nested Enumerator or the GoSub Return address.

Expected totals: four worker entries, three worker tails (the second fault is skipped), two handler entries, four GoSub returns, five getter/setter calls (two attempts for the first element plus one for each of the remaining three), one outer enumerator and two inner enumerators. This test is committed but not yet confirmed by a successful Go test run.


## CI runner diagnosis

The rerun of workflow `47776166846` completed both jobs as failures in approximately two seconds, but the raw GitHub job payloads contain `steps: []`, `runner_id: 0`, and no runner name. The run produced no artifacts; the job-log endpoint returned `BlobNotFound`. This indicates the jobs failed before a runner executed workflow steps, so the result does not diagnose a Go compile/test failure. Keep validation marked unverified until a run actually allocates a runner and reports steps.


## Atomic transfer of procedure recovery payload

Refactored the procedure-level `Resume` dispatch to call `resumeExecutionState.takeRecovery()`. The method transfers the one-shot continuation payload—nested continuation, retry continuation, loop callback, suspended GoSub frames, and saved With stacks—as a single snapshot, then clears those fields together. It deliberately leaves the procedure's error policy, handler status, and fault index intact. Added `TestResumeExecutionStateTakeRecoveryTransfersOneShotPayloadAtomically` to verify both ownership transfer and preservation of procedure policy. Commits: `f6ba185b` (`execution_frame.go`), `c79f97f0` (`context.go`), `a17886aa` (regression test). This is a runtime refactor with regression coverage; execution remains unverified until CI can allocate a runner.


## Err.Clear and last-raised Error() across Resume Next

Added `TestErrClearInsideResumeNextHandlerPreservesLastRaisedError` in `internal/interpreter/err_object_test.go` (commits `3bc5ebfd`, `1b11e846`). A division-by-zero fault enters a procedure handler; the handler reads `Err.Number`/`Err.Description` and `Error()`, calls `Err.Clear`, then executes `Resume Next`. The resumed procedure must observe public `Err.Number = 0`, while `Error()` without an argument continues to expose the most recently raised error description. The test also verifies the statement after the fault executes and the handler-active flag is cleared. This is committed regression coverage; no passing test result is claimed pending runner-backed CI.
