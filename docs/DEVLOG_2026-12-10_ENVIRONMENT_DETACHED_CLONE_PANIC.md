# Environment detached clone-batch panic/reentrancy regression — 2026-12-10

## Change

Added `TestEnvironmentDetachedCloneBatchPreservesReentrantRegistrationAfterPanic` in `internal/interpreter/environment_pending_clone_reentrancy_test.go`.

The regression exercises the Environment-owned detached cleanup batch:

1. A failed clone rollback is registered as the older pending handle.
2. While Close retries that detached handle, its Release callback re-registers the same handle and transfers a distinct pending handle.
3. The callback then panics. The retry boundary must convert the panic into a retryable error.
4. The older failed handle must be restored before the callback-enqueued handle; the duplicate same-handle registration must not create another queue entry.
5. A later Close retries both obligations and completes the Environment without losing either handle or releasing a successful leaf twice.

## Expected invariants

- Detached-batch callbacks run without holding the queue mutex.
- Same-handle re-registration is deduplicated while the handle remains in the set.
- Distinct callback-enqueued work remains in the live queue after a panic.
- Failed older work is prepended ahead of newer work.
- Close remains incomplete until every retry obligation is discharged.

## Validation

The test is committed as a regression addition. It has not been executed in this workflow. Do not report it as passing until a Go 1.23 runner provides actual test-step logs. Required follow-up remains `gofmt`, the focused interpreter test, `go test ./...`, `go test -race ./...`, and `go vet ./...`.
