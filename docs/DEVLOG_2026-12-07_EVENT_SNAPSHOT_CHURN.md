# Concurrent event snapshot churn regression (2026-12-07)

## Change

Added `internal/interpreter/class_event_snapshot_churn_concurrency_test.go`.

Sixteen goroutines repeatedly register a class-event handler, take a dispatch snapshot while other goroutines mutate the listener registry, invoke the stable snapshot, and unsubscribe. The test verifies that snapshots never contain nil handlers, callbacks are actually invoked, and the listener registry is empty after all workers finish.

This complements the single-unsubscribe contention test and the sequential mutation-during-dispatch test. It is intended to provide useful coverage under Go's race detector.

## Verification

- Commit: `d08a719cd1a87fe4d1ad6c72742c1955bc7a60c5`.
- No push workflow run was returned at inspection time. Compilation, unit tests, and race detection remain unverified.
