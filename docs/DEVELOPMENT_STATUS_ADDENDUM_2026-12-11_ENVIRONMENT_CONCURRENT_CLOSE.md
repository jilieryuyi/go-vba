# Environment concurrent Close during clone rollback retry

Date: 2026-12-11

## Regression added

Added `TestEnvironmentCloseRejectsConcurrentCloseWhileCloneRollbackIsInFlight` in `internal/interpreter/environment_concurrent_clone_cleanup_close_test.go`.

The test creates a failed object-reference clone whose rollback Release callback blocks on its retry. While the first `Environment.Close` owns the detached cleanup batch and is inside that callback, a second `Close` must fail admission with `ErrEnvironmentClosing`.

Assertions cover:
- the second Close does not start a duplicate Host Release;
- the detached cleanup batch is not stolen or re-enqueued while the first Close is active;
- the owning Close completes after the Host callback is released;
- a subsequent Close is idempotent and the Environment reports completed teardown.

This complements both owner-ordering cases in `environment_inflight_clone_cleanup_close_test.go`: an external Retry racing Environment.Close, and an external Retry attempting to steal Environment's in-flight retry.

## Commit

- `df75d5d52e9c7378da9727058e6233d27ae94e73` — concurrent Close regression.

## Validation

The regression is committed but has not been executed locally. The latest GitHub Actions run available before this change failed immediately with no job steps or retrievable logs; no passing test result is claimed. CI runner allocation/execution must be restored before treating this test as verified.
