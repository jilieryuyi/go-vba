# Reentrant activation cleanup registration

## Change

Added `internal/interpreter/procedure_frame_cleanup_reentrant_enqueue_test.go`.

The regression models an owned-object Release callback that registers a second procedure activation cleanup obligation while `EvaluationContext.Close` is processing a detached activation batch. It asserts that:

- the newly registered activation is not overwritten by the active detached batch;
- the first Close does not mark the context closed while the new obligation remains;
- a subsequent Close visits the newly registered activation; and
- both object references are released exactly once.

This tests the lifecycle queue contract at the procedure-activation boundary, complementing the existing host-transaction cleanup queue tests.

## Validation

The regression has been committed but has not been executed locally. GitHub Actions runner allocation remains unreliable; no passing test result is claimed.
