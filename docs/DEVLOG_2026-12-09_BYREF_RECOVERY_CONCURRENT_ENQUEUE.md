# Concurrent ByRef recovery enqueue regression

Date: 2026-12-09

Added a deterministic concurrency regression for targeted recovery. While task 1 is blocked inside its Host restore callback, a new task is appended under the recovery mutex. Completing the targeted retry must remove only task 1 and preserve the concurrently enqueued task with its stable ID, pending state, and untouched destination.

The test protects the live-queue reconciliation rule: retry works from a snapshot, but final removal is applied to the current queue rather than replacing it with a stale snapshot.

Verification is pending CI execution. Run gofmt, go test ./internal/interpreter, go test -race ./internal/interpreter, go test ./..., and go vet ./... before treating this change as verified.
