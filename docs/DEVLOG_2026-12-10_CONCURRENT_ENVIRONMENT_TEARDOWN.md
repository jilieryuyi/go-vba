# Concurrent Environment teardown regression tests — 2026-12-10

## Coverage added

Added two deterministic synchronization tests to `internal/interpreter/environment_parent_lifecycle_regression_test.go`.

- `TestEnvironmentConcurrentCloseRejectsSecondTeardown`: blocks the first Host Release callback, invokes a second `Close` concurrently, and asserts that the second call returns `ErrEnvironmentClosing`. The first call must complete exactly one Host Release and publish `closeComplete` only after the callback is released.
- `TestEnvironmentParentCloseWaitsWhileChildReleaseIsInFlight`: blocks a child Environment's Host Release callback while the parent attempts to close. The parent must return `ErrEnvironmentCleanupPending` and must not publish completion until the child finishes. A parent retry must then complete.

The tests use channels to establish the in-flight state rather than sleeps, so the assertions do not depend on scheduler timing. The Release-call counter is atomic because it is observed across goroutines.

## Verification

Code commit: `f56f41ec886235be2e5f20dfabf09ca0c9cff3bb`.

No local Go test or race test was run in this environment. Prior Actions runs have failed before exposing any job steps, so CI cannot currently provide a meaningful test result. The new run must be inspected for job steps and logs before treating the tests as verified.

## Follow-up

If these tests pass under `go test -race ./...`, extend coverage to concurrent child creation versus parent Close. That boundary is distinct from child teardown: creation must either register under the parent before it transitions to closed, or fail without leaving an untracked child.
