# Development status addendum — cleanup queue phase back-edges

Date: 2026-12-09

## P10-18 investigation: callbacks can enqueue earlier-phase obligations

EvaluationContext.Close drains context-owned cleanup queues in dependency order:

1. Host ByRef leases
2. Host enumerators
3. rejected Host argument transactions
4. class disposal and file closure
5. clone/Variant/frame/l-value cleanup
6. Static and Environment teardown

A callback in a later queue can register work in an earlier queue. For example, an enumerator release can enqueue a Host lease release; a transaction cleanup can enqueue an enumerator release. The earlier queue has already been detached and drained for the current Close pass. The existing pre-class barrier must therefore prevent the current pass from crossing into class disposal while any such back-edge remains pending.

Added internal/interpreter/context_cleanup_queue_handoff_test.go with table-driven regression coverage for:

- Enumerator callback -> Host lease cleanup
- Transaction callback -> Enumerator cleanup

Each case verifies that the later-phase callback runs once, the newly registered earlier-phase callback does not run in the same pass, Close reports ErrHostCleanupPending and leaves the context open, and a second Close drains the earlier-phase callback before completing teardown.

## Validation

The test and this record are committed. The available GitHub Actions run for the preceding commit reported failures for both Linux and Windows jobs, but the connector did not expose step summaries or downloadable job logs (the log endpoint returned 404). The current commit has not yet produced a confirmed passing run. Do not treat this regression test as executed until CI reports a successful run.

## Next

- Extend back-edge coverage to Clone, Variant, Frame, and LValue queues.
- Audit callback reentrancy and ownership transfer semantics for each queue.
- Determine whether dependency tokens can express cross-queue prerequisites without weakening retry safety.

### CI observation after the test commit

GitHub Actions run 17449 for commit ad0e3856e933ad669f2ab2859425464510c68dae completed with failure in both the Linux and Windows jobs. The job API returned no step summaries, the artifact list was empty, and the job-log download endpoint returned 404. The failure therefore remains unlocalized; it is not evidence that this test passed or that a specific Go assertion failed. The later documentation commits have no associated run in the workflow-run lookup. CI diagnostics must be restored before treating this branch as validated.

## Phase-boundary enforcement

The teardown implementation now checks for newly pending work immediately after each late cleanup batch:

- Clone cleanup stops the pass if Host lease, enumerator, transaction, or Clone work remains.
- Variant cleanup additionally treats newly pending Variant work as a barrier.
- Frame cleanup additionally treats newly pending Frame work as a barrier.
- LValue cleanup checks the complete context cleanup queue set.

This prevents a callback from registering an earlier-phase obligation and allowing the current pass to continue through dependent later phases. Forward handoffs to a later phase may still be processed in the same pass; back-edges and same-phase re-enqueues are deferred to the next Close.

Added a regression test in context_cleanup_queue_handoff_test.go: a pending procedure Frame owns an object whose Release callback registers a Host lease cleanup. The first Close must return ErrHostCleanupPending without marking the context closed; the second Close drains the Host lease and completes teardown.

## Validation note

The implementation and regression test are committed, but no successful CI result has been confirmed for these commits. Prior Actions runs reported failed Linux and Windows jobs without accessible step details or logs. Do not infer test success from commit creation.

### Latest CI runs

The phase-barrier source commit (run 17454), Frame regression-test commit (run 17455), and documentation commit (run 17458) each reported failures in both Linux and Windows jobs. For run 17458, the job API returned no step details and both log downloads returned 404. The failure is still unlocalized. No test pass is claimed.

## Variant and LValue back-edge coverage

Added table-driven coverage for both Variant and persistent LValue cleanup callbacks that register a Host lease cleanup. Each case asserts that the first Close stops at the queue boundary, leaves the context retryable, and does not execute the newly registered Host lease callback in the same pass. A second Close drains the lease and completes teardown.

These cases complement the existing Enumerator -> Host lease, Transaction -> Enumerator, and Frame -> Host lease tests. They verify callback handoff from two additional late cleanup queues. They do not yet prove every possible queue-to-queue edge; in particular, explicit Clone retry-handle creation and cross-queue dependency tokens remain under investigation.

### CI run 17460 metadata

The run for the Variant/LValue regression-test commit failed in both jobs. The run metadata shows both jobs created and completed within approximately two seconds, with `runner_id: 0`, empty step arrays, and no runner names. This is consistent with failure before any recorded job step, but the available API response does not state the root cause. Job-log downloads remain unavailable; therefore compilation and test execution are still unverified.

## Clone retry back-edge coverage

Added a runtime-backed regression for the actual PendingObjectReferenceCleanup.Retry() path. The initial partial clone fails and its rollback Release fails, causing EvaluationContext.cloneOwnedObjectReferences to retain the runtime retry handle. During the later context Close, retrying that handle performs the next Release attempt; that Release callback registers a Host lease cleanup. The Clone phase must stop immediately, return ErrHostCleanupPending, and leave the context retryable. A subsequent Close drains the lease and completes teardown.

The fixture is shared with the existing environment partial-clone tests. Its new optional context hook is nil for those existing tests, so their prior standalone cleanup behavior is unchanged.

### CI status for Clone retry regression

The fixture update commit was checked by run 17465 and the Clone retry regression commit by run 17466. Both runs failed in both Linux and Windows jobs. Their job APIs returned null step details and no downloadable logs. Run 17465 lasted about five seconds and run 17466 about four seconds. The root cause remains unknown; no Go test result can be inferred.

## LValue to Frame back-edge coverage

Added TestEvaluationContextCloseDefersFrameRegisteredByLValueCleanup. The LValue cleanup callback registers a pending procedure Frame, which belongs to an earlier cleanup phase. The first Close must retain that Frame and return ErrHostCleanupPending; the second Close closes the Frame and completes teardown. This complements the LValue -> Host lease case by checking a distinct queue edge rather than only the earliest cleanup queue.

### CI status for LValue -> Frame regression

The regression-test commit was checked by workflow run 17471. Both the Go 1.23 Linux test job and Windows native Automation job failed. The job response again contains null step details and no downloadable job logs, so the failure cannot be localized and no compilation or test-pass claim is made.
