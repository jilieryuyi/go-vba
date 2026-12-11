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

## Additional regression — direct owned-object Release callback

Added `TestEnvironmentConcurrentCloseRejectsSecondTeardownPass` in `internal/interpreter/environment_close_reentrant_release_test.go`. Unlike the clone-rollback retry test above, this pauses the ordinary owned object's `Close` callback itself. A competing Close must return `ErrEnvironmentClosing`; after release, the first teardown completes, the callback count remains exactly one, and idempotent Close does not repeat it.

Commit: `156bfa30e22c3c404af1c3d1c8b12645df3b6541`.

Not executed locally; no test or race-detector success is claimed.

## CI observation

Workflow run `48699183294` (run 22666) for the direct-release regression commit completed with both Go 1.23 jobs failed. The Jobs API returned no steps and no per-job log URLs; the run had no uploaded diagnostic artifacts. The run metadata shows it completed within seconds, but the available evidence does not identify the cause. It is therefore not valid to infer that source tests ran or failed, and no test pass is claimed.
