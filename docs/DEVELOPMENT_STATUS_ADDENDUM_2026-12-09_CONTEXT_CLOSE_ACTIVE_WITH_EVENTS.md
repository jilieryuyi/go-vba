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
locally in this environment. The test commit triggered Actions run `48335593966`; the documentation commit
triggered run `48335626227`. Both runs failed before runner allocation: the
Linux and Windows jobs each reported `runner_id: 0` and zero steps. No Go test,
race, vet, or formatting step ran. This is an infrastructure blockage, not a
passing test result or a code-level test failure.
