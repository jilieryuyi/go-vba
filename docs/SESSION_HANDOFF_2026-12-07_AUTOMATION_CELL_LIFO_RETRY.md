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
- Hardened `WithEvents` teardown: `detachWithEvents` now invalidates generations once, runs every unsubscribe independently, preserves panic `error` causes, and reattaches only failed unsubscribe callbacks for the next disposal retry. `finishDisposeUnderGuard` aggregates detach errors while continuing field/Static cleanup. Added `events_detach_retry_test.go` to prove later unsubscriptions run after a panic, only failed callbacks retry, and successful callbacks/generation invalidation are not repeated (commits `beccd9d6`, `51a8ba62`, `3160de56`, `a0c5d87a`, `539b9a50`). The disposed predicate also now requires the WithEvents unsubscribe queue to be empty; otherwise the instance remains registered so `EvaluationContext.Close` can retry it..
- Latest Actions run `47781011983` for commit `9107ea6c` again ended before executing either job: both Linux Go 1.23 and Windows native Automation report `runner_id: 0`, empty runner names, and no steps. No compile/test result is available for the WithEvents changes.
- Improved partial class-construction failure reporting in `newClassInstanceDefinition`: the deferred cleanup path now joins owned-resource cleanup failures with the original field/`Class_Initialize` construction error, and the explicit initializer-error cleanup was removed to avoid an immediate duplicate cleanup attempt. The existing Class_Initialize failure regression now also asserts that a fully-cleaned failed instance is unregistered (commits `f7985359`, `c585b130`).
- Validation remains unconfirmed; no successful Go test or formatting run is claimed.

## Next work

1. Obtain a CI run that actually allocates Linux and Windows runners. The retry of run `47779368251` also failed before job steps: both jobs completed in about two seconds with `runner_id: 0`, empty `steps`, and no runner names. A later commit currently has no associated push run. Treat this as an Actions dispatch/runner infrastructure problem, not as a Go test result.
2. Validate atomic `takeRecovery()` ownership under multi-level handler re-entry, including successive secondary Err.Raise propagation across three procedure activations; the regression is committed but still requires a runner-backed test result.
3. Extend recovery coverage to other statement forms that suspend continuations, including With/property calls and enumerator writeback, without restarting already-active execution state.
4. Keep Office-specific object models behind the existing Host Adapter boundary; do not rebuild the existing Go Office kernel.

- Hardened partial `WithEvents` rollback during binding (commits `1b7856cb`, `4d894f1e`, `8f8312b7`): subscription rollback callbacks now run through `invokeContextCleanup` independently; a panic does not stop later rollback callbacks, the original panic cause remains discoverable, and only failed unsubscribe handles are retained in `withEventsUnsubs` for a later bind/disposal retry. The same path is used when handler validation, subscription creation, storage assignment, or post-assignment disposal checks fail, and when old subscriptions are removed after a successful replacement. Added `TestWithEventsRollbackRetainsOnlyFailedUnsubscribers` to cover panic isolation and retry. No runner-backed validation is available yet.
- Follow-up source review found `events.go` uses `sync.Mutex` to make class event unsubscribe callbacks idempotent but did not import `sync`; added the missing import in commit `c905e4a0`. This source-level issue reinforces that the current Actions failures cannot be treated as test evidence because no runner starts. The new rollback helper uses the existing generic `invokeContextCleanup` panic boundary and retains only failed callbacks.
- Clarified the `WithEvents` replacement commit boundary (commits `838e4a62`, `1fd0de4f`): after the new source binding is committed, failure to unsubscribe the previous source is now reported explicitly as “binding committed, but previous subscription cleanup failed” rather than looking like the assignment itself was rolled back. Added a regression proving that the new binding's unsubscribe handle remains queued alongside only the failed old-source handle, and that both are eventually released on disposal. Validation remains unconfirmed pending a runner-backed CI job.
- Documented the public Host event-source lifecycle contract in `internal/runtime/events.go` (commit `2deaebe0`): subscription failure must be atomic; unsubscribe must be idempotent and concurrency-safe, prevent new callback admissions before returning, must not invoke the handler itself, and may allow an already-running callback to finish. Automation event write-back remains synchronous with the underlying dispatch. These are adapter obligations, not claims that arbitrary host implementations have already been validated.

- Added `internal/interpreter/resume_label_unwinds_nested_foreach_with_test.go` (commit `35b8c8cf`): a host-backed `For Each` contains a `With` scope whose failing statement is handled by `On Error GoTo`; `Resume Finished` must abandon the active loop/With continuation, jump to the label, avoid restarting the enumerator, preserve Err metadata, and leave no With/continuation state behind. Devlog: `docs/DEVLOG_2026-12-07_RESUME_LABEL_NESTED_SCOPE_UNWIND.md`. Validation remains unconfirmed; no local Go test or formatting run was performed.

- Extended `resume_state_atomic_test.go` (commit `e2b39001`) to assert that an invalid `Resume <label>` preserves the saved With receiver cell stack by identity, while a valid label jump clears both the With value stack and cell stack. This protects the paired value/cell ownership invariant; devlog: `docs/DEVLOG_2026-12-07_RESUME_WITH_CELL_STACK_ATOMICITY.md`. No local test/gofmt or runner-backed validation is claimed.

- Added `property_let_set_resume_next_byref_integration_test.go` (commit `057b29dc`): a caller under `On Error Resume Next` invokes both indexed Property Let and Property Set accessors that mutate ByRef arguments before raising. The regression asserts caller continuation, visible completed ByRef writes (including object replacement), final Err metadata, and restored handler/procedure frames. Devlog: `docs/DEVLOG_2026-12-07_PROPERTY_LET_SET_RESUME_NEXT_BYREF.md`. No local formatting/test result is claimed; CI runner allocation remains unresolved.

- Added `TestHostSetterPreservesCallbackPanicAndRetriesSnapshotRelease` to `host_member_ownership_test.go` (commit `44e9aca4`). It forces the Host setter callback and the first snapshot Release to panic together; verifies the original callback panic is preserved, the failed owned snapshot is retained in `pendingVariantCleanup`, and a later `EvaluationContext.Close` drains the retry. Devlog: `docs/DEVLOG_2026-12-07_HOST_SETTER_PANIC_CLEANUP.md`. No local Go test/gofmt result is claimed.

- Added `TestHostSetterCleanupContinuesInReverseOrderAndRetriesOnlyFailedSnapshot` (commit `ad75f05f`). Two independently owned Host setter snapshots are released in reverse acquisition order; the newest snapshot fails once, cleanup still releases the older snapshot, and only the failed newest snapshot is retried by `EvaluationContext.Close`. Expected observed order is `2, 1, 2`. Devlog: `docs/DEVLOG_2026-12-07_HOST_SETTER_LIFO_CLEANUP.md`. No local Go test/gofmt result is claimed.

- Added `TestHostMemberCallSupportsNestedReentryWithIndependentResultOwnership` (commit `6bbc2038`). An outer Host member callback re-enters `invokeHostMemberCall` on the same `EvaluationContext`; the inner call returns an alias of its argument, and the outer call returns the inner retained result. The test asserts independent reference retention at each boundary, argument cleanup without invalidating the result, and exactly-once final release. Devlog: `docs/DEVLOG_2026-12-07_REENTRANT_HOST_MEMBER_OWNERSHIP.md`. No local Go test/gofmt result is claimed.

- Added `TestNestedHostMemberPanicPreservesCauseAndRetriesBothArgumentCleanups` (commit `18b42d73`). The same EvaluationContext is re-entered; the inner Host callback panics, and both inner/outer argument Release hooks also panic once. The regression verifies preservation of the original callback panic, retention of both failed cleanup obligations, and successful exactly-once Release on a later `Close`. Devlog: `docs/DEVLOG_2026-12-07_NESTED_HOST_PANIC_CLEANUP.md`. No local Go test/gofmt result is claimed.

- Added `TestNestedHostMemberErrorCleansInnerResultAndBothArgumentScopes` (commit `8261abb7`). An inner Host adapter returns an owned object result together with an error during same-context re-entry. The regression checks error identity propagation, release of the raw error-path result, cleanup of both inner and outer argument snapshots, and no double Release during later Context.Close. Devlog: `docs/DEVLOG_2026-12-07_NESTED_HOST_ERROR_CLEANUP.md`. No local Go test/gofmt result is claimed.

- Added `TestNestedHostMemberOuterResultRetainFailureRollsBackInnerResult` (commit `6f0bc258`). The inner call succeeds and retains an object; the outer call's second AddRef attempt fails. The regression checks rollback of the inner retained result, release of the inner raw temporary and outer arguments, absence of lost cleanup obligations, and no double Release on later Context.Close. Devlog: `docs/DEVLOG_2026-12-07_NESTED_HOST_RESULT_RETAIN_ROLLBACK.md`. No local Go test/gofmt result is claimed.

- Added `TestThreeLevelHostMemberResultRetentionFailureRollsBackEveryOwnershipLayer` (commit `3ed2dd59`). Three nested Host invocation boundaries successively retain the same returned object graph; the third AddRef fails. The test checks cleanup of the raw result and both intermediate retained results, all three argument scopes, absence of stranded cleanup obligations, and no double Release on later Context.Close. Devlog: `docs/DEVLOG_2026-12-07_THREE_LEVEL_HOST_OWNERSHIP_ROLLBACK.md`. No local Go test/gofmt result is claimed.


## Latest runtime coverage — concurrent cell retry

- Added `internal/runtime/automation_owned_reference_cell_concurrent_retry_test.go` (commit `39715633`).
- The regression blocks a cell owner's Release callback during `RetryCleanup`, starts a second retry concurrently, and verifies that the second pass cannot execute concurrently or release the same owner twice.
- After the active pass completes, the waiting retry observes the drained queue; the test also checks empty owner/resource-scope queues and idempotent subsequent cleanup.
- Devlog: `docs/DEVLOG_2026-12-07_AUTOMATION_CELL_CONCURRENT_RETRY.md`.
- Validation remains unconfirmed until GitHub Actions allocates runners and executes the Go test steps.

## Latest transaction-state coverage — Commit versus Rollback

- Added `internal/runtime/automation_owned_reference_commit_rollback_concurrency_test.go` (commit `85eee8ce`).
- The test pauses Commit after publication while the superseded owner's external Release callback is blocked. A concurrent Rollback must promptly reject the terminal transaction without duplicating cleanup or undoing the published value.
- It also verifies that the committed value/version remain visible during cleanup and after the retained cleanup obligation is retried.
- Devlog: `docs/DEVLOG_2026-12-07_AUTOMATION_COMMIT_ROLLBACK_CONCURRENCY.md`.
- Validation remains unconfirmed pending a runner-backed Go test execution.

## Latest transaction concurrency coverage — single Commit publisher

- Added `internal/runtime/automation_owned_reference_concurrent_commit_test.go` (commit `8b0a10fc`).
- Eight goroutines race to Commit one transaction. The winning Commit publishes once and blocks during the superseded owner's external Release callback; the other seven calls must promptly reject the terminal transaction without waiting or publishing again.
- The regression checks one version increment, stable committed data during cleanup, retained cleanup failure, and successful retry without changing the committed value.
- Devlog: `docs/DEVLOG_2026-12-07_AUTOMATION_CONCURRENT_COMMIT.md`.
- Validation remains unconfirmed until CI executes Go steps on an allocated runner.

## Latest deterministic conflict handling

- Fixed `AutomationOwnedReferenceTransaction.Commit` to validate snapshots in sorted cell-identity order rather than randomized Go map iteration (commit `91c24fa9`).
- Added `internal/runtime/automation_owned_reference_conflict_determinism_test.go` (commit `9b368c56`): two simultaneously conflicting cells, supplied in reverse order, must always report the lexicographically first identity.
- Devlog: `docs/DEVLOG_2026-12-07_AUTOMATION_CONFLICT_DETERMINISM.md`.
- This is an observable determinism fix; it does not change transaction conflict or rollback semantics.

## Latest concurrent read/write coherence coverage

- Added `internal/runtime/automation_owned_reference_concurrent_read_write_test.go` (commit `667a8461`).
- One writer performs 500 sequential value/version publications while four readers repeatedly capture independent snapshots. Each snapshot must contain a value equal to its captured version, proving the value and version belong to the same publication.
- The test closes every read snapshot and verifies the final value/version pair.
- Devlog: `docs/DEVLOG_2026-12-07_AUTOMATION_READ_WRITE_COHERENCE.md`.
- Test execution remains unverified until CI obtains a runner and executes Go steps.

## Latest snapshot cleanup/Close race fix

- Fixed `AutomationOwnedReferenceCell.closeSnapshot`: when a snapshot Release fails after the cell has closed, the failed owner (or fallback cleanup scope) is retained and an immediate serialized `RetryCleanup` is triggered. This prevents late snapshot cleanup from remaining stranded after Close's final drain.
- Regression: `internal/runtime/automation_owned_reference_snapshot_close_race_test.go`.
- Source fix commit: `a536e641`; regression commits: `748b26cb`, `7ac2cee6`, `f96919c9`.
- Devlog: `docs/DEVLOG_2026-12-07_AUTOMATION_SNAPSHOT_CLOSE_RACE.md`.
- Test execution remains pending runner-backed CI.

## Latest late pinned-snapshot cleanup fix

- Fixed a second late-cleanup path in transaction Begin: `retainPendingOwner` now deduplicates and immediately invokes `RetryCleanup` when the source cell is already closed. Begin's pin/snapshot/adoption failure paths now preserve any retry error in their returned error.
- Regression: `internal/runtime/automation_owned_reference_late_pinned_cleanup_test.go`.
- Source commits: `21eaf124`, `c1c14a0a`; regression: `bb311b95`; devlog: `docs/DEVLOG_2026-12-07_AUTOMATION_LATE_PINNED_CLEANUP.md`.
- Runner-backed test execution remains pending.

## Latest Rollback/Stage race regression

- Added `internal/runtime/automation_owned_reference_rollback_stage_race_test.go` (commits `0797cdfd`, `469ebbce`).
- Deterministically blocks Stage's candidate clone, executes Rollback, then resumes the clone. The test verifies terminal-state rejection, exactly-once cleanup of the rejected candidate, and empty staged/snapshot/pending transaction state.
- Devlog: `docs/DEVLOG_2026-12-07_AUTOMATION_ROLLBACK_STAGE_RACE.md` (commit `32d61081`).
- This is a regression-coverage addition; no source defect was confirmed in the inspected Stage/Rollback path. Runner-backed execution remains pending.

## Latest Read/Rollback cleanup fix

- Defect: a Read-held snapshot pin could defer the snapshot owner's final Close until after Rollback detached it. If that final Release failed, the Read stack returned while the owner-level retry scope was no longer reachable from the transaction.
- Fix: `AutomationOwnedReferenceTransaction.Read` now re-enqueues the pinned owner when `snapshotPinned` fails after the transaction has become closed. It does not enqueue live owners on failures in an open transaction.
- Regression: `internal/runtime/automation_owned_reference_read_rollback_cleanup_test.go` (commit `d8160a23`, assertion refinement `e20e3eb7`).
- Source: `bfcec43c`. Devlog: `docs/DEVLOG_2026-12-07_AUTOMATION_READ_ROLLBACK_CLEANUP.md` (commit `f09e1381`).
- Test execution is pending runner-backed CI.

## Latest direct-cell Read/Write cleanup fix

- Defect: direct cell Read pins the current owner while cloning outside the cell lock. Concurrent Write detaches and defers closing that owner. If the deferred final Release fails, the old owner could become unreachable from the cell's retry queue.
- Fix: `AutomationOwnedReferenceCell.Read` reattaches a failed pinned owner when it has been detached; it deduplicates registration and immediately retries if the cell is already closed. A still-current owner is left in place.
- Source: `0885923b`. Regression: `internal/runtime/automation_owned_reference_cell_read_write_cleanup_test.go` (`3bd3e5e8`). Devlog: `docs/DEVLOG_2026-12-07_AUTOMATION_CELL_READ_WRITE_CLEANUP.md` (`0d36795a`).
- Runner-backed test execution pending.
