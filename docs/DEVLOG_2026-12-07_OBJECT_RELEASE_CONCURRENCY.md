# Object reference release reentrancy and concurrency — 2026-12-07

Added `internal/runtime/object_reference_close_state_concurrency_test.go`.

Coverage:
- A Release callback re-enters the same close state. The nested attempt must return `ErrObjectReferenceReleaseInProgress` and must not invoke a second Release callback.
- A second goroutine attempts close while the first Release callback is blocked. It must receive the in-progress error; after the first release succeeds, subsequent close attempts are idempotent.
- A Release callback that returns a transient error leaves the close state retryable; a subsequent attempt succeeds.

The tests use channels to control the concurrent interleaving and bounded waits to avoid hanging indefinitely.

The test file was committed in two small commits: initial addition `ef495c441307e8943e6d4ab2e9e1710293e9cb9e`, followed by removal of an unused import `5709a4ee989f1e26943e18935f84dd7dfa9cc2ba`.

Runner-backed validation is pending. Previous Actions runs have failed without job step metadata or logs, so no test-pass claim is made.
