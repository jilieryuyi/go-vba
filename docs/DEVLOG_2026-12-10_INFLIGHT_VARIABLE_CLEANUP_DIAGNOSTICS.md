# In-flight variable cleanup diagnostics — 2026-12-10

## Problem

Environment cleanup diagnostics counted only `variable.pendingObjectCleanup`. The retry path detaches that queue before invoking Host Release callbacks so reentrant registrations cannot overwrite the active batch. During the callback, the active references were therefore invisible to `CleanupDiagnostics`, even though they were still owned and Release had not returned.

The existing regression `TestEnvironmentCleanupDiagnosticsCountInFlightVariableObjectRelease` exposed this gap by querying diagnostics from inside the Release callback.

## Change

- Added `pendingObjectCleanupInFlight` to the variable cleanup state.
- Incremented the count when a detached object-cleanup batch enters Release processing and decremented it with a defer after processing.
- Included in-flight entries in Environment cleanup diagnostics.
- Included in-flight entries in `hasPendingCleanupObligations`, so lifecycle decisions do not treat a detached active batch as empty.
- Used a count rather than a second mutable queue so nested/reentrant retry scopes compose without replacing one another's active batch count.

## Validation

- Production change committed as `917ba0f27cd6cbc96ff7002be153d054ee2ba29d`.
- The regression test already existed in `internal/interpreter/environment_parent_lifecycle_regression_test.go` and now exercises the production diagnostics path.
- No local Go toolchain execution is claimed.
- The immediately preceding CI run failed before exposing any job steps or logs (both Linux and Windows jobs had empty step lists); that result is not evidence of a source test failure. The CI run for this commit must be inspected separately.
