# Nested Host partial-clone cleanup retry — 2026-12-07

Added `internal/interpreter/host_member_partial_clone_retry_test.go`.

`TestNestedHostPartialCloneRollbackReleaseFailureRetriesOnContextClose` exercises a nested result-retention failure where the outer Host clone returns both a non-nil partially acquired reference and an error. The partial reference's first Release attempt fails transiently.

The test verifies that:
- the runtime preserves the failed rollback in `EvaluationContext.pendingCloneCleanup`;
- already released raw and intermediate results are not released twice;
- `EvaluationContext.Close` retries the retained partial-clone cleanup;
- a subsequent Close remains idempotent.

Commit: `ada2d00bb220f88e58ab47295fc4396f98f92e84`.

The regression is committed but is not claimed as passing until CI executes a runner-backed Go test job. The prior Actions run exposed failed jobs without step metadata or retrievable logs, so its conclusion does not establish a source-level test failure.
