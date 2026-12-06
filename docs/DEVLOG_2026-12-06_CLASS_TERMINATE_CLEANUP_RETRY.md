# Development Log: Class_Terminate One-Shot Cleanup Retry

Date: 2026-12-06

## Scope

Verify the class lifecycle invariant when user code completes but releasing a COM reference owned by the instance fails. Cleanup retries must not re-enter `Class_Terminate`.

## Change

Added `TestClassTerminateRunsOnceWhenCOMCleanupMustBeRetried` to `internal/interpreter/class_instance_cleanup_test.go`.

The regression creates a VBA class whose `Class_Terminate` increments an instance field, then injects one failure into the COM object's `Close` operation. It checks that:

- the first explicit release reports the COM cleanup failure;
- `Class_Terminate` has completed exactly once;
- the failed environment remains attached to the instance;
- a second explicit release retries the retained COM reference;
- the second release does not invoke `Class_Terminate` again;
- disposal completes after the COM release succeeds.

This complements the temporary ByRef cleanup retry test by covering the class-level lifecycle callback boundary.

## Validation status

The regression is committed, but CI did not start either job: the latest workflow attempt completed with failure and returned no job steps. Downloading the job logs also returned a missing-log response. Therefore no Go compilation or test result is available from that run. Do not interpret the runner startup failure as a passing or failing test result.

When an actionable Go 1.23 runner is available, run:

```sh
gofmt -w internal/interpreter/class_instance_cleanup_test.go
go test ./internal/interpreter -run 'TestClass(TerminateRunsOnceWhenCOMCleanupMustBeRetried|InstanceTemporaryArgumentCleanupRetriesOnlyFailedCells|InstanceDispose)' -count=1
go test ./...
go test -race ./...
go vet ./...
```

## Invariants retained

- `Class_Terminate` is a one-shot callback, including when subsequent cleanup needs retries.
- Failed COM releases remain owned and retryable; successful releases are not repeated.
- Temporary host-supplied ByRef cells are owned by the class instance only when they are detached temporaries; caller-backed aliases remain borrowed.
- Office object-model integration remains a later Host Adapter to the user's existing Go Office kernel.
