# Development status addendum — reentrant Host ByRef recovery enqueue

Date: 2026-12-09

## Delivered

- Added `TestBatchByRefRecoveryPreservesTaskEnqueuedReentrantlyByHostCallback` in `internal/interpreter/class_byref_recovery_reentrant_enqueue_test.go`.
- Added `TestBatchByRefRecoveryPreservesReentrantEnqueueWhenHostCallbackFails`: a callback enqueues a second obligation and then returns an error; the test checks that the original task is retained as Failed, the new task remains Pending, and a later retry drains both obligations.
- Commits: `c05a4a3780f35f298e862e473b1d787963095f48`, `2ec3f61caaf5f47234d89e66667e8d64f839e7c6`, `7deab9da20ec596fb700c8abfea62a0c1c109453`.
- The first retained compensation task invokes a Host `Write` callback. During that callback, the adapter synchronously enqueues a second recovery obligation on the same class instance.
- The regression asserts that the active batch completes only its original snapshot, preserves the newly enqueued task as Pending, and does not execute that task prematurely.
- A subsequent batch restores the second Host location exactly once and drains the queue.
- Commit: `c05a4a3780f35f298e862e473b1d787963095f48`.

## Verification

- No workflow run was returned immediately after the push-triggered lookup for the latest test commit. The previous run `48240884082` failed both jobs before any step was reported; job logs returned 404 (`BlobNotFound`).
- Local Go execution is unavailable in this session. Compilation, focused tests, full suite, race detector, and vet are therefore **unverified**.
- The latest earlier workflow run `48238307439` failed both Linux and Windows jobs with `steps: null` and no logs. It does not establish a source-level failure or a passing result for this new commit.

## Scope

This is an interpreter lifecycle regression for Host ByRef compensation queue ownership. It does not change VBA language semantics or claim Office/COM compatibility. The language runtime remains independent of the user's existing Go Office kernel; Office integration remains an adapter concern.

## Next

- Confirm the new regression is compiled and run by a functioning Go 1.23 runner.
- Run focused recovery tests, `go test ./...`, `go test -race ./...`, and `go vet ./...`.
- Extend reentrant-enqueue coverage to a callback that enqueues a task and then panics, verifying cleanup and queue retention under panic unwinding.
