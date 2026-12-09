# Context Close During an Active WithEvents Commit

Date: 2026-12-09

## Coverage added

Added `internal/interpreter/context_close_active_with_events_commit_test.go`
with `TestContextCloseRetainsClassWhileWithEventsCommitIsActive`.

The test constructs a real class instance with a one-shot `Class_Terminate`
marker, acquires the same per-instance commit pin used by WithEvents assignment,
and attempts `EvaluationContext.Close` while that pin remains active.

It verifies that the close pass:

- reports class cleanup pending and disposal in progress;
- leaves the context in its retryable closing state;
- retains the class instance and its field environment;
- does not invoke `Class_Terminate` while the commit pin is held.

After releasing the pin, a second `Context.Close` must dispose and unregister the
instance, invoke `Class_Terminate` exactly once, and complete idempotently.

This complements the active Host ByRef recovery and active invocation shutdown
tests by exercising the WithEvents commit admission barrier through the
context-level teardown path. The test deliberately holds the lifecycle pin
rather than depending on scheduler timing, so the interleaving is deterministic.

## Validation status

The test was fetched back from GitHub after creation but has not been executed
locally in this environment. The most recent known Actions run before this
change failed before runner allocation (both jobs reported `runner_id: 0` and
zero steps). Check the run triggered by the new commit before treating the
coverage as validated.
