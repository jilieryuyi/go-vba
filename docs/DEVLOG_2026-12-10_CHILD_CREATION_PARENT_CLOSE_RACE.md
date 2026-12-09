# Child creation versus parent teardown — 2026-12-10

## Regression coverage

Added `TestEnvironmentChildCreationRacingParentClose` to `internal/interpreter/environment_parent_lifecycle_regression_test.go`.

The test performs 100 barrier-started races between `NewChildEnvironmentChecked(parent)` and `parent.Close()`. It accepts only the two valid lifecycle outcomes:

1. Child creation succeeds and registers the child. Parent teardown cannot complete while that child remains live; a transient `ErrEnvironmentClosing` is allowed when the constructor's read lease overlaps the parent's exclusive lifecycle attempt. Closing the child and retrying the parent must complete the hierarchy.
2. Parent teardown wins. Child creation returns `ErrEnvironmentParentClosed` with no child, and the parent is (or can be retried to) fully closed.

This exercises the existing lock protocol: child creation holds the parent's `dispatchMu.RLock` through the children-map insertion, while parent Close obtains `dispatchMu.TryLock` before publishing the closed state and inspecting registered children. The test is intended to validate that protocol, not introduce a second synchronization mechanism.

## Verification status

Test commit: `0d812301d4c7d6fa1024c420c8a0e1714d9e68b8`.

No local Go test or race test was executed. CI results must be inspected before treating this coverage as passing.
