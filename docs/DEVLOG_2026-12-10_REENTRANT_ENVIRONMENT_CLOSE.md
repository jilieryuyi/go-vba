# Reentrant Environment.Close from Host Release — 2026-12-10

## Regression coverage

Added `TestEnvironmentCloseRejectsReentrantCloseFromHostRelease` to `internal/interpreter/environment_parent_lifecycle_regression_test.go`.

The test declares an owned object whose Host Release callback calls `Environment.Close` again on the same Environment. The nested call must return `ErrEnvironmentClosing`; it must not start a second teardown pass. The outer Close must still complete and publish `closeComplete`, and a later Close remains idempotent.

This documents and locks down the intended lifecycle contract implemented by the `closing` guard: callbacks may re-enter the API, but recursive teardown is rejected rather than recursively draining the same ownership graph.

## Verification status

The test was committed, but not executed locally in this environment. The recent GitHub Actions runs continue to report both jobs as failed with empty `steps` arrays, and the job log endpoint has not yielded usable logs. Therefore no test-pass claim is made.

## Follow-up

Next inspect concurrent Close callers and parent/child close ordering. Preserve the current non-blocking `dispatchMu.TryLock` contract unless a reproducible race or deadlock demonstrates a defect.
