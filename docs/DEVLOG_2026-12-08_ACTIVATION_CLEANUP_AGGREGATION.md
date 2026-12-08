# Procedure activation cleanup failure aggregation

## Change

Added `TestContextCloseAggregatesActivationCleanupFailuresAndRetriesBoth` in `internal/interpreter/procedure_frame_cleanup_aggregate_retry_test.go`.

The regression constructs two independently retained procedure activation frames. One frame's owned object returns an ordinary Release error; the other panics with an error-valued payload. The first `EvaluationContext.Close` must:

- attempt cleanup in both frames rather than stopping at the first failure;
- preserve both failure categories in the aggregate error (`errors.Is` and `errors.As`);
- retain both incomplete activation frames for retry; and
- avoid marking either object closed prematurely.

A second `Close` must retry both obligations, complete each Release exactly once, and empty the retained activation queue.

## Validation

This commit adds regression coverage only. The test has not been executed locally. GitHub Actions status must be checked independently; no test pass is claimed.
