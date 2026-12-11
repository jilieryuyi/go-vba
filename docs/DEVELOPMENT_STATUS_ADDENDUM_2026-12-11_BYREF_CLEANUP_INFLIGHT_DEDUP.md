# GoVBA continuation — ByRef cleanup queue in-flight ownership

Date: 2026-12-11

## Changes

Commits:

- `8628880` — `fix(runtime): retain ByRef cleanup ownership during concurrent retries`
- `d97ea02` — `test(runtime): cover concurrent ByRef cleanup enqueue during retry`

The callback-scoped ByRef cleanup queue now tracks references currently being retried separately from references waiting in the pending slice.

Previously, a concurrent enqueue could observe that a retry had temporarily removed an item from the pending slice and append the same reference again. If the in-flight retry then succeeded, this could leave a stale duplicate queued for an already-closed reference.

The queue now:

1. Marks each selected reference in an in-flight set while holding the queue mutex.
2. Ignores duplicate enqueue attempts while that reference is being retried.
3. Removes the in-flight marker after the retry attempt.
4. Requeues only failed references, preserving retry ownership.
5. Converts cleanup callback panics into errors so failed cleanup remains retryable rather than escaping and abandoning queue bookkeeping.

Added `TestNativeAutomationEventByRefCleanupQueueDeduplicatesWhileRetryIsInFlight`. It blocks a resource release while the STA retry is active, attempts a duplicate enqueue, then verifies successful cleanup leaves no stale queue entry and invokes the release exactly once.

## Validation status

The change is committed to `main`, but has not been compiled or executed in this environment. The GitHub Actions run for commit `d97ea02` completed as failure with no step summaries returned for either Ubuntu or Windows jobs. Consequently, no formatting, test, race, vet, or native Windows pass is claimed.

Required checks remain:

- `gofmt -l .`
- focused Windows/amd64 ByRef cleanup queue regression
- `go test ./...`
- `go test -race ./...`
- `go vet ./...`
- Windows amd64 and arm64 test-binary cross-compilation
- native Windows Automation tests

## Next

Obtain usable runner diagnostics for the Actions failures, then execute the focused regression and full validation matrix. Continue reviewing ByRef cleanup queue shutdown semantics so an STA cannot be closed while it still owns retryable native releases.
