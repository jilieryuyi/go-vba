# Session handoff — Automation ByRef cell LIFO retry (2026-12-07)

## Current delivery

- Runtime fix 2106d99c: AutomationOwnedReferenceCell cleanup retries release pending owners in reverse acquisition order and restore failed owners to acquisition order before reentrant queue merging.
- Regression test a86764f1: sequential A/B/C release failures, C/B/A retry order, queue drainage, idempotency.
- Reentrant regression test c4063f27: B's Release callback registers newer D while A/B remain failed; next retry must be D/B/A.
- Devlog: DEVLOG_2026-12-07_AUTOMATION_CELL_REENTRANT_LIFO.md.

## Verification status

Not verified. Actions run `47777263769` failed both Go 1.23 and Windows native Automation jobs with `steps: null`, `logs_url: null`; fetching both job logs returned GitHub `BlobNotFound`. The earlier run `47776166846` attempt 2 likewise had no executed steps or artifacts. The available evidence points to a failure before usable runner logs were produced, not a diagnosed Go test failure. Do not infer code correctness from these failures. Do not claim gofmt, compilation, focused tests, full tests, race, vet, or Windows Automation passed.

## Latest interpreter coverage

- Added `internal/interpreter/foreach_assignment_resume_test.go` (commits 070fa722, fb5fc7cc, and febc82a2).
- Covers failed ByRef-style control-variable writeback with `Resume` retry, `Resume Next` element skip, repeated `Resume` retry of the same yielded element, and nested inner/outer For Each recovery without enumerator restart.
- Devlog: `docs/DEVLOG_2026-12-07_FOREACH_BYREF_ASSIGNMENT_RECOVERY.md`.
- Added `internal/interpreter/gosub_nested_property_resume_retry_test.go` (commit `a8119320`): a caller-level bare Resume retries a nested Property Get/Let assignment inside a GoSub target; asserts getter/setter re-entry and one-time GoSub Return consumption.
- Devlog: `docs/DEVLOG_2026-12-07_GOSUB_NESTED_PROPERTY_RESUME.md`.
- Added `internal/interpreter/gosub_foreach_writeback_resume_test.go` (commits `7e9d7b72`, `1febb88e`): bare Resume retries the same Host-backed For Each control-variable writeback inside a GoSub target; Resume Next skips only the failed element and advances the same enumerator. Both assert GoSub Return is consumed exactly once.
- Added `TestResumeNextInsideGoSubPreservesNestedForEachAroundPropertyLetFault` (commit `601aeabc`) in `internal/interpreter/gosub_nested_foreach_resume_next_test.go`: nested object-backed enumerators surround a GoSub Property Get/Let fault; Resume Next skips the failed assignment, then returns through GoSub without restarting either loop.
- Added `TestResumeRetriesRepeatedPropertyLetFaultInsideNestedForEachGoSub` (commit `cd934acf`) in the same test file: two consecutive Property Let faults are handled by bare Resume; the full assignment is re-evaluated while prior worker statements and both enumerators are preserved.
- Added `TestResumeThenResumeNextAcrossRepeatedPropertyLetFaultInsideNestedForEachGoSub` (commits `f0fd1623`, `6addcdc9`, `8b1a00de`): first failure uses bare Resume, second uses Resume Next, verifying the retry and skip paths compose across nested loops and GoSub.
- Refactored procedure-level Resume dispatch to transfer all one-shot recovery fields with `resumeExecutionState.takeRecovery()` (`f6ba185b`, `c79f97f0`) and added an ownership/policy regression test (`a17886aa`).
- Added `internal/interpreter/err_clear_recovery_lifecycle_test.go` (commits `c14215fb`, `194319fb`): verifies Err.Clear versus Error() last-raised state, replacement by a later handled error, and clearing Err inside an active GoTo handler before Resume Next.
- Added `internal/interpreter/error_handler_reentry_test.go` (commit `b855f056`): verifies an error raised inside an already-active GoTo handler propagates as the secondary error, does not recursively re-enter that handler, and prevents later handler statements from running.
- Added `internal/interpreter/nested_handler_secondary_raise_test.go` (commit `2013af08`): verifies an explicit Err.Raise inside a callee's active handler unwinds to the caller handler with secondary Number/Source/Description and Error() metadata intact; caller Resume Next skips the failed call and resumes after it.
- Added `internal/interpreter/multi_level_handler_unwind_test.go` (commit `6a2c065a`): verifies a leaf handler's secondary error reaches the middle handler, a second Err.Raise from that handler reaches the outermost handler, and the outer handler sees the newest error metadata before Resume Next.
- Added `internal/interpreter/recursive_handler_secondary_raise_test.go` (commit `9e749d98`): recursively enters three independent error-handler activations; the deepest primary error is replaced by a secondary Err.Raise at each activation, and the outermost secondary error propagates with frame cleanup and Err metadata intact.
- Added `internal/interpreter/caller_resume_retries_recursive_call_test.go` (commit `10e3e045`): caller-level bare Resume replays the complete three-level recursive procedure call after the deepest activation fails. The second traversal must create six total activations with fresh per-activation locals, preserve first-traversal side effects, and complete each worker tail only on the successful traversal.
- Added `internal/interpreter/caller_resume_recursive_byref_retry_test.go` (commit `e7f46d9c`): a caller-level bare Resume retries a three-level recursive ByRef procedure after the deepest activation raises. The test asserts that first-traversal ByRef mutations are retained, the same caller cell is forwarded through all six fresh activations, per-activation locals reset, and continuation/frame state is fully restored.
- Added `internal/interpreter/caller_resume_recursive_byref_gosub_test.go` (commit `199444f4`): a deepest-level failure inside a recursive GoSub target propagates to the caller, whose bare Resume replays the entire recursive call. The test checks preservation of six ByRef mutations across both traversals, fresh activation locals, one failed plus three successful GoSub entries, correct Return/continuation drainage, and final Err metadata.
- Added `internal/interpreter/recursive_resume_next_gosub_test.go` (commit `6333e076`): three recursive activations each enter their own GoSub target under `On Error Resume Next`; a division-by-zero in the deepest target must skip only the failing statement, execute the target tail, Return through the correct GoSub frame, and continue each caller's post-GoSub statements. Checks Err.Number=11 and complete frame/continuation cleanup.

- Added `internal/interpreter/resume_next_gosub_callee_failure_test.go` (commit `ec605c20`): a recursive caller enters a GoSub target, invokes a callee whose active handler raises a secondary error, and must Resume Next after that call while preserving the GoSub Return frame, continuing target/caller tails, and retaining the secondary Err metadata. Validation remains unconfirmed.

- Added `internal/interpreter/recursive_resume_next_gosub_callee_with_foreach_test.go` (commits `548ee32f`, `f3722824`): three recursive activations each iterate the same Host-backed collection, enter a `With` scope and activation-local GoSub, then call a callee whose active handler raises a secondary error. Caller `Resume Next` must skip only the failed call, preserve the current enumerator/With receiver/GoSub Return, execute the worker tail, and drain all frame state. Expected aggregate member accumulation is 9 across three activations and two items each. Validation remains unconfirmed.

- Added `internal/interpreter/context_transaction_cleanup_retry_test.go` (commit `17d5ccdb`): while `EvaluationContext.Close` drains a detached rejected-Begin transaction cleanup batch, an older callback fails and registers newer cleanup work. The first Close must retain both obligations without executing the newly registered callback; the second Close must retry the older failed obligation before the newer one, then close the context exactly once.

- Fixed `retryContextCleanup` to preserve an `error` panic payload as a wrapped cause instead of flattening it to text (commit `de68953f`). Added `context_transaction_cleanup_panic_test.go` (commit `22eac78b`) to assert `errors.Is` can identify the adapter panic cause, the failed cleanup obligation remains queued, and a later `Close` retries it successfully.

- Hardened `EvaluationContext.Close` so a panic from one instance's `Class_Terminate` is captured as a cleanup error, does not prevent later instances from being disposed, and retains the failed instance for a subsequent Close retry. `invokeContextCleanup` now preserves `error` panic payloads with `%w` (commit `e2893def`). Added `context_class_terminate_panic_test.go` (commits `6f5dd094`, `40b68495`, `981da86b`) to verify `errors.Is` on the original panic cause, continuation to a later instance, and no repeated successful termination during retry.

- Latest Actions run `47780459482` (commit `de1f6043`) again failed before executing either job: Linux Go 1.23 and Windows native Automation both report `runner_id: 0`, empty runner names, and empty `steps`. This is not evidence of a Go test failure and does not validate the new Class_Terminate panic regression.
- Hardened `WithEvents` teardown: `detachWithEvents` now invalidates generations once, runs every unsubscribe independently, preserves panic `error` causes, and reattaches only failed unsubscribe callbacks for the next disposal retry. `finishDisposeUnderGuard` aggregates detach errors while continuing field/Static cleanup. Added `events_detach_retry_test.go` to prove later unsubscriptions run after a panic, only failed callbacks retry, and successful callbacks/generation invalidation are not repeated (commits `beccd9d6`, `51a8ba62`, `3160de56`).
- Validation remains unconfirmed; no successful Go test or formatting run is claimed.

## Next work

1. Obtain a CI run that actually allocates Linux and Windows runners. The retry of run `47779368251` also failed before job steps: both jobs completed in about two seconds with `runner_id: 0`, empty `steps`, and no runner names. A later commit currently has no associated push run. Treat this as an Actions dispatch/runner infrastructure problem, not as a Go test result.
2. Validate atomic `takeRecovery()` ownership under multi-level handler re-entry, including successive secondary Err.Raise propagation across three procedure activations; the regression is committed but still requires a runner-backed test result.
3. Extend recovery coverage to other statement forms that suspend continuations, including With/property calls and enumerator writeback, without restarting already-active execution state.
4. Keep Office-specific object models behind the existing Host Adapter boundary; do not rebuild the existing Go Office kernel.
