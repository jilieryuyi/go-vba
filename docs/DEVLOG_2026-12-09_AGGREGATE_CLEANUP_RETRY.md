# P10-23 — Aggregate event and environment cleanup retries

Date: 2026-12-09

## Change

Added `TestClassInstanceDisposeAggregatesEventFieldAndStaticCleanupRetries`.

The test injects three independent cleanup failures into one class instance:

- A `WithEvents` unsubscribe callback panics once.
- An owned object reference in the instance field environment fails release once.
- An owned object reference in a Static-local environment fails release once.

A second unsubscribe callback and the successful parts of the resource cleanup must still run during the first disposal attempt. The first attempt must retain only the failed unsubscribe callback and both failed environment obligations. The retry must complete all three failed operations without invoking the successful unsubscribe callback again.

The test also verifies that the instance remains in the context registry while cleanup is pending and is unregistered only after all obligations are discharged.

## Existing behavior confirmed by inspection

- `Environment.Close` walks owned cells in reverse declaration order and accumulates errors while continuing through the remaining cells.
- `finishDisposeUnderGuard` attempts event detachment, temporary argument cleanup, fields, and every Static environment before deciding whether the instance is disposed.
- Successful event unsubscribe callbacks are removed from the retry set; failed callbacks remain pending.

## Commit

- Aggregate cleanup regression: `f797fbf`
- Runtime import correction: `7b724c1`

## Verification

The change is committed to `main`. It has not been executed locally in this session. Run:

```sh
gofmt -w internal/interpreter/class_instance_with_events_cleanup_retry_test.go
go test ./internal/interpreter -run 'TestClassInstanceDisposeAggregatesEventFieldAndStaticCleanupRetries|TestClassInstanceDisposeRetainsFailedWithEventsCleanupForRetry'
go test ./...
go test -race ./...
```

Do not treat the test as passing until CI or a local Go toolchain confirms it.
