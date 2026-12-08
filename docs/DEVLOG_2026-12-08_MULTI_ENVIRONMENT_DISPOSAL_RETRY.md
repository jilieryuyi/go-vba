# 2026-12-08 — Multi-environment disposal retry

## Change

Added `TestClassDisposalContinuesAfterFieldCleanupFailureAndRetriesStaticLocals` to `internal/interpreter/class_runtime_test.go`.

The test installs independently owned host references in both the instance field Environment and a per-instance Static-local Environment. Each host lease fails its first Close and succeeds on retry.

It verifies that:
- a field cleanup failure does not prevent Static-local cleanup from being attempted;
- both failed environments remain attached to the instance for retry;
- the instance is not marked disposed while either cleanup remains pending;
- a second ReleaseObject retries both leases and completes disposal;
- repeated release does not close already released references again.

This exercises the existing cleanup loop in `finishDisposeUnderGuard` and its interaction with Environment.Close retry state. It does not claim to solve reference cycles or automatic cycle collection.

## Commit

- `ef340093f2ddc0df0addf231d1b3f5342db997df`

## Verification

No local Go tests or formatting were run. CI must provide validation; no passing result is claimed.
