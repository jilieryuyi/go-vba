# Development plan addendum — reentrant Host ByRef recovery enqueue

Date: 2026-12-09

## Tasks

- [x] Add an end-to-end batch recovery regression where a Host Write callback synchronously enqueues another compensation task.
- [x] Assert the active batch does not consume or execute work added after its initial batch snapshot.
- [x] Assert the newly enqueued task remains Pending and is completed by a later batch exactly once.
- [ ] Run the focused recovery tests on Go 1.23.
- [ ] Run `go test ./...`, `go test -race ./...`, and `go vet ./...`.
- [ ] Verify Linux and Windows Actions with actual job steps and logs.
- [x] Add a failure-path regression where the callback enqueues a new task and then returns an error; verify both tasks retain their independent states.
- [x] Add a panic-path regression where the callback enqueues a new task and then panics; verify panic propagation and queue retention.
- [ ] Define and test post-panic recovery state normalization so the interrupted task can be safely retried without remaining stuck InProgress.

## Acceptance criteria

The callback may enqueue work while the recovery batch is executing, but the batch must process only the work selected at its start. New work must remain owned by the instance, preserve stable task identity and queue ordering, and be retryable on a later pass. No completed task may be replayed, and no new task may be silently dropped.
