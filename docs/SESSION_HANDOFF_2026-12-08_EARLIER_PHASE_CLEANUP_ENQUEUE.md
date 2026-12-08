# Session handoff — earlier-phase cleanup obligations registered during teardown (2026-12-08)

## Implementation

Commit: `339337b234c02762f7f6cb3ac5b20e32cb4a60f8`

Extended `internal/interpreter/context_cleanup_late_phase_enqueue_test.go` with a table-driven regression covering three cleanup queues:

- Host ByRef lease cleanup
- Host enumerator cleanup
- Rejected Host transaction cleanup

Each queue is intentionally populated by a callback while the root environment is being closed, after that queue's normal teardown phase has already run. The test verifies that the obligation is not invoked inline, remains attached, keeps the context in a retryable closing state, and is invoked exactly once by the next `Close`.

This complements the existing late-frame-enqueue test, which covers work registered into a later teardown phase. Together they exercise both directions of phase-boundary registration: work enqueued after its phase must be retained for a subsequent close; work enqueued for a not-yet-run phase can be handled by the same close.

## Validation

The change was committed through GitHub. No local Go execution is available in this workflow. The latest known Actions run before this code commit had `runner_id=0` and empty job steps on both Linux and Windows, so it did not execute the test suite. Check the workflow for this exact commit and do not report the test as passing unless a runner executes it.

## Next

- Verify this regression on an allocated Go 1.23 Linux runner and Windows Native Automation runner.
- Continue auditing cleanup queue ownership at phase boundaries, especially callbacks that enqueue clone, Variant, activation-frame, and persistent-lvalue cleanup after those queues have been drained.
- Preserve the rule that teardown remains retryable until every cleanup obligation is discharged.

## Architecture boundary

This is generic VBA interpreter/runtime lifecycle work. Office-specific document/application behavior remains outside GoVBA and belongs behind the Host Adapter connected to the user's existing Go Office kernel.
