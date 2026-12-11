# ByRef cleanup retry failure during concurrent enqueue

Date: 2026-12-11

## Change

Commit: `85fa8b8`

Added `TestNativeAutomationEventByRefCleanupQueueRetainsSingleRetryAfterConcurrentEnqueueAndFailure` to cover the failure branch of the in-flight deduplication protocol.

The test deliberately blocks a cleanup callback after the queue has moved its reference into the in-flight set. A concurrent enqueue is attempted while the reference is absent from the pending slice. The callback then fails, and the test checks that:

- The retry reports the injected cleanup failure.
- Exactly one pending queue entry is restored.
- The concurrent enqueue did not create a second entry.
- A subsequent retry succeeds.
- The release callback is attempted exactly twice overall.
- No stale queue entry remains after success.

This complements the success-path test `TestNativeAutomationEventByRefCleanupQueueDeduplicatesWhileRetryIsInFlight`.

## Validation

The code and test have been committed to `main`. They have not been executed locally. The Actions run created for this commit was queued at the time this note was written; no test result is claimed.

Required validation remains formatting, focused Windows/amd64 tests, full `go test ./...`, `go test -race ./...`, `go vet ./...`, Windows amd64/arm64 cross-compilation, and native Windows Automation tests.

## Follow-up

After runner execution becomes available, inspect both success and failure paths under the race detector. Then audit shutdown ordering so retryable ByRef cleanup cannot outlive its owning STA.
