# Native event unsubscribe retains owners across ByRef cleanup retry — 2026-12-11

## Change

Refactored the unsubscribe closure in `internal/runtime/automation_event_source_windows.go` to use `closeNativeAutomationEventSubscription`. The helper preserves the required ownership order:

1. Unadvise the connection point.
2. Retry ByRef callback-resource cleanup on the source STA.
3. Release the connection-point reference.
4. Close the event sink on the source STA.

Any failure stops teardown at that point. In particular, if ByRef cleanup fails after Unadvise succeeds, the point and sink remain alive and the unsubscribe closure remains retryable. A subsequent call sees the subscription's successful Unadvise as idempotent, retries cleanup, then proceeds with point and sink destruction.

Added `TestNativeAutomationEventUnsubscribeRetainsOwnersUntilByRefCleanupRetry` in `internal/runtime/automation_event_sink_windows_test.go`. The test uses a real `NativeAutomationSTA`, a controlled connection-point vtable, and an injected cleanup lease that fails once. It verifies:
- Unadvise happens exactly once and on the owning STA.
- The first unsubscribe attempt returns the injected cleanup error.
- ConnectionPoint and Event Sink remain alive after that failure.
- A second unsubscribe attempt retries the retained cleanup and only then releases the point and sink.
- Cleanup is retried exactly once, all native cleanup callbacks remain on the owning STA, and the pending queue is empty after success.
- A deferred fixture cleanup releases owners even if an assertion fails.

The COM connection-point vtable and resource Release are controlled test seams. This is not an Office-server integration test.

## Commits

- Teardown helper and production closure refactor: `aa4051f1d6ef83aa910ad35d3ffb5ead173e3d8c`.
- Retry/ownership regression: `523c48bd78d0bf23fa479e1f74ec2ed74130a50c`.
- Ensure fixture teardown on assertion failure: `e82fcd2e75b97de6c106d37ccf22171a68dc9ab3`.

## Validation

No Actions workflow run or commit status is visible for the latest test commit at inspection time. No local Windows Go execution is available in this environment. The new test is committed but **unexecuted and unverified**; no pass is claimed.

## Next

- Obtain actionable Windows Actions job steps/logs and execute the focused regression.
- Add a higher-level `NativeAutomationEventSource.SubscribeAutomationEvent` test covering the same failure/retry sequence through the returned unsubscribe closure, including WithEvents cleanup-boundary retry.
- Continue the full Windows native and Go 1.23 format/test/race/vet matrix before marking this workstream verified.
