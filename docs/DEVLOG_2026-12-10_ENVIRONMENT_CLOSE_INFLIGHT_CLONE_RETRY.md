# Environment Close during an externally in-flight clone cleanup — 2026-12-10

## Change

Added `TestEnvironmentClosePreservesCloneCleanupRetainedDuringExternalRetry` in `internal/interpreter/environment_inflight_clone_cleanup_close_test.go`.

The regression starts `PendingObjectReferenceCleanup.Retry` on an external goroutine and blocks inside the lease's Release callback. While the same handle is still in the retrying state, it is handed to an Environment and `Environment.Close` is invoked.

The test requires Close to report `runtime.ErrObjectReferenceReleaseInProgress`, preserve exactly one queued cleanup handle, and avoid issuing another Release. After the external retry completes, a second Close must drain the completed handle without a third Release.

This complements the EvaluationContext-level in-flight retry/Close regression by covering the Environment owner boundary directly.

## Validation

The test was committed as `5fb578e2e74f3d54e1aaa2b2f4c77730669909f5`. It has not been executed locally in this environment. GitHub Actions results must be inspected for actual job steps before claiming the test passes; recent workflow runs have reported failures with empty step arrays and unavailable logs.
