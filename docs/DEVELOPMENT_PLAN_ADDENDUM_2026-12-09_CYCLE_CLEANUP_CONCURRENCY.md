# Development plan addendum — 2026-12-09: cycle cleanup concurrency and registry audit

## Newly tracked work

### P0 — Restore actionable CI diagnostics

- Investigate why failed Actions jobs expose empty step summaries and why job-log downloads return BlobNotFound.
- Confirm workflow permissions, job cancellation/timeout behavior, and whether the run is failing before runner steps start.
- Do not mark interpreter tests green until the actual Go test command has a successful result.

### P1 — Concurrent retry of one partially disposed instance

- Arrange for the first resource Close call to block and fail after release, while two independent callers attempt to retry the same instance.
- Assert the disposal state machine admits only one active cleanup attempt, does not double-run Class_Terminate, and leaves a deterministic retry result for the losing caller.
- Repeat with the first cleanup attempt succeeding to cover both completion and retry paths.

### P1 — EvaluationContext.Close interleaving

- Race context shutdown against a cycle unwind and against a pending cleanup retry.
- Specify whether Close waits, returns an in-progress error, or aggregates the failure; ensure a subsequent Close can complete.
- Verify no environment or instance registry lock is held while user-defined Close callbacks execute.

### P1 — Failed-instance registry reachability

- After a multi-node cycle has multiple failed resources, inspect the context's instance registry and verify every not-fully-disposed instance remains available for retry.
- Verify successfully disposed peers are unregistered exactly once and are not retained by stale cycle edges.
- Verify a successful retry unregisters the final pending instance.

## Latest implementation checkpoint

Regression test: `TestThreeNodeCycleRetainsMultipleFailedCleanupNodesForRetry` in `internal/interpreter/class_mutual_reference_cycle_cleanup_test.go`.

Status addendum: `docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-09_MULTI_NODE_CYCLE_FAILURES.md`.

The test commit is `7063868632f0b87a19c1d7b043fe8119130a7c07`. Its Actions run failed in both jobs, but job step summaries were empty and job-log downloads returned BlobNotFound. Compilation and runtime behavior therefore remain unverified until CI diagnostics are restored or the tests can be run in a working Go environment.
